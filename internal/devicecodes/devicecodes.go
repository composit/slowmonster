package devicecodes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"git.sr.ht/~mr_mattr/slowmonster/internal/clitokens"
	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// DeviceCode is the persistent shape of a device_codes row.
type DeviceCode struct {
	ExpiresAt         time.Time  `db:"expires_at"`
	ClientName        *string    `db:"client_name"`
	ApprovedAt        *time.Time `db:"approved_at"`
	ApprovedUserID    *uuid.UUID `db:"approved_user_id"`
	ApprovedTokenName *string    `db:"approved_token_name"`
	DeniedAt          *time.Time `db:"denied_at"`
	UserCode          string     `db:"user_code"`
	DeviceCodeHash    []byte     `db:"device_code_hash"`
	ID                uuid.UUID  `db:"id"`
}

// DeviceCodePrefix is the literal prefix returned to clients in /oauth/device/code.
const DeviceCodePrefix = "slm_dc_"

// UserCodeLength is the number of characters in a user_code (before display formatting).
const UserCodeLength = 8

// userCodeAlphabet excludes visually-ambiguous chars (O/0, I/1).
const userCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

const deviceCodeRandomBytes = 32

func generateDeviceCode() (string, []byte, error) { //nolint:gocritic // unnamedResult: (plaintext, hash, error) result types are self-evident
	deviceCodeEncoding := base32.StdEncoding.WithPadding(base32.NoPadding)

	buf := make([]byte, deviceCodeRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("devicecodes: rand: %w", err)
	}

	body := strings.ToLower(deviceCodeEncoding.EncodeToString(buf))
	plain := DeviceCodePrefix + body

	sum := sha256.Sum256([]byte(plain))

	return plain, sum[:], nil
}

func generateUserCode() (string, error) {
	alphabetLen := big.NewInt(int64(len(userCodeAlphabet)))

	var b strings.Builder

	b.Grow(UserCodeLength)

	for range UserCodeLength {
		n, err := rand.Int(rand.Reader, alphabetLen)
		if err != nil {
			return "", fmt.Errorf("devicecodes: rand int: %w", err)
		}

		b.WriteByte(userCodeAlphabet[n.Int64()])
	}

	return b.String(), nil
}

// NormalizeUserCode strips dashes and whitespace and uppercases. Use it
// on any user-supplied user_code before lookup.
func NormalizeUserCode(s string) string {
	var b strings.Builder

	b.Grow(len(s))

	for _, r := range s {
		switch {
		case r == '-' || r == ' ' || r == '\t':
			continue
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - ('a' - 'A'))
		default:
			b.WriteRune(r)
		}
	}

	return b.String()
}

// FormatUserCode inserts a dash in the middle of an 8-char code for
// display. Codes that aren't UserCodeLength are returned unchanged.
func FormatUserCode(code string) string {
	if len(code) != UserCodeLength {
		return code
	}

	half := UserCodeLength / 2 //nolint:mnd // split the code into two equal halves

	return code[:half] + "-" + code[half:]
}

// HashDeviceCode returns the SHA-256 hash for a plaintext device_code.
// Used by the /oauth/token handler to look up the row.
func HashDeviceCode(plain string) []byte {
	sum := sha256.Sum256([]byte(plain))

	return sum[:]
}

// DeviceCodeTTL is how long a device_code remains valid.
const DeviceCodeTTL = 10 * time.Minute

// PurgeOlderThan is the grace window used by PurgeExpired.
const PurgeOlderThan = 1 * time.Hour

// CreateResult is what Create returns: the row plus the plaintext
// device_code (only available at creation time).
type CreateResult struct {
	DeviceCodePlain string
	UserCodePlain   string
	Row             DeviceCode
}

const userCodeCollisionRetries = 10

// Create opportunistically purges old rows and inserts a fresh
// device_code + user_code. Retries on user_code collision.
func Create(ctx context.Context, clientName string) (CreateResult, error) {
	if err := PurgeExpired(ctx); err != nil {
		// Purge is best-effort; do not block creation.
		_ = err
	}

	plain, hash, err := generateDeviceCode()
	if err != nil {
		return CreateResult{}, err
	}

	var clientPtr *string
	if clientName != "" {
		clientPtr = &clientName
	}

	for range userCodeCollisionRetries {
		userCode, ucErr := generateUserCode()
		if ucErr != nil {
			return CreateResult{}, ucErr
		}

		id := uuid.Must(uuid.NewV7())

		row := DeviceCode{
			ID:             id,
			DeviceCodeHash: hash,
			UserCode:       userCode,
			ClientName:     clientPtr,
			ExpiresAt:      time.Now().Add(DeviceCodeTTL),
		}

		_, execErr := database.Pool.Exec(ctx,
			`INSERT INTO device_codes
			   (id, device_code_hash, user_code, client_name, expires_at)
			 VALUES (@id, @device_code_hash, @user_code, @client_name, @expires_at)`,
			pgx.NamedArgs{
				"id":               id,
				"device_code_hash": hash,
				"user_code":        userCode,
				"client_name":      clientPtr,
				"expires_at":       row.ExpiresAt,
			})
		if execErr == nil {
			return CreateResult{
				Row:             row,
				DeviceCodePlain: plain,
				UserCodePlain:   userCode,
			}, nil
		}

		var pgErr *pgconn.PgError
		if errors.As(execErr, &pgErr) && pgErr.Code == "23505" {
			// unique_violation — most likely user_code; retry.
			continue
		}

		return CreateResult{}, fmt.Errorf("devicecodes: insert: %w", execErr)
	}

	return CreateResult{}, errors.New("devicecodes: insert: too many user_code collisions") //nolint:err113 // local sentinel
}

// LookupByDeviceCodeHash fetches the row by hash. Returns ErrNotFound,
// ErrExpired, ErrAlreadyDenied as appropriate (callers care about state).
// ErrAlreadyApproved is not returned — approved rows are a normal step
// in the redemption flow and the caller distinguishes via ApprovedAt.
func LookupByDeviceCodeHash(ctx context.Context, hash []byte) (DeviceCode, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, device_code_hash, user_code, client_name, expires_at,
		        approved_at, approved_user_id, approved_token_name, denied_at
		 FROM device_codes WHERE device_code_hash = @hash`,
		pgx.NamedArgs{"hash": hash})
	if err != nil {
		return DeviceCode{}, fmt.Errorf("devicecodes: lookup: %w", err)
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[DeviceCode])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DeviceCode{}, ErrNotFound
		}

		return DeviceCode{}, fmt.Errorf("devicecodes: collect: %w", err)
	}

	if row.ExpiresAt.Before(time.Now()) {
		return row, ErrExpired
	}

	if row.DeniedAt != nil {
		return row, ErrAlreadyDenied
	}

	return row, nil
}

// LookupByUserCode fetches a row by user_code, normalized. Same error
// shape as LookupByDeviceCodeHash.
func LookupByUserCode(ctx context.Context, userCode string) (DeviceCode, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, device_code_hash, user_code, client_name, expires_at,
		        approved_at, approved_user_id, approved_token_name, denied_at
		 FROM device_codes WHERE user_code = @user_code`,
		pgx.NamedArgs{"user_code": NormalizeUserCode(userCode)})
	if err != nil {
		return DeviceCode{}, fmt.Errorf("devicecodes: lookup by user_code: %w", err)
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[DeviceCode])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DeviceCode{}, ErrNotFound
		}

		return DeviceCode{}, fmt.Errorf("devicecodes: collect: %w", err)
	}

	if row.ExpiresAt.Before(time.Now()) {
		return row, ErrExpired
	}

	if row.DeniedAt != nil {
		return row, ErrAlreadyDenied
	}

	return row, nil
}

// Approve stamps approval onto the row. Errors if the row no longer
// exists, is denied, or is already approved (state-changed protection).
func Approve(ctx context.Context, id, userID uuid.UUID, tokenName string) error {
	tag, err := database.Pool.Exec(ctx,
		`UPDATE device_codes
		 SET approved_at = now(),
		     approved_user_id = @user_id,
		     approved_token_name = @token_name
		 WHERE id = @id
		   AND approved_at IS NULL
		   AND denied_at IS NULL
		   AND expires_at > now()`,
		pgx.NamedArgs{
			"id":         id,
			"user_id":    userID,
			"token_name": tokenName,
		})
	if err != nil {
		return fmt.Errorf("devicecodes: approve: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// Deny stamps denial onto the row. Errors if the row no longer exists,
// is approved, or is already denied.
func Deny(ctx context.Context, id uuid.UUID) error {
	tag, err := database.Pool.Exec(ctx,
		`UPDATE device_codes
		 SET denied_at = now()
		 WHERE id = @id
		   AND approved_at IS NULL
		   AND denied_at IS NULL
		   AND expires_at > now()`,
		pgx.NamedArgs{"id": id})
	if err != nil {
		return fmt.Errorf("devicecodes: deny: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// DeleteByID removes a row regardless of state. Used after the CLI's
// poll observes a terminal state (expired or denied) so it isn't
// re-observed.
func DeleteByID(ctx context.Context, id uuid.UUID) error {
	_, err := database.Pool.Exec(ctx,
		`DELETE FROM device_codes WHERE id = @id`,
		pgx.NamedArgs{"id": id})
	if err != nil {
		return fmt.Errorf("devicecodes: delete: %w", err)
	}

	return nil
}

// RedeemTx is the transactional finalization step: re-read FOR UPDATE,
// verify the row is approved and not expired, insert the cli_tokens
// row, delete the device_codes row, return the token plaintext.
func RedeemTx(ctx context.Context, id uuid.UUID) (plain string, tokenRow clitokens.Token, err error) { //nolint:nonamedreturns // multi-return clarity
	tx, txErr := database.Pool.Begin(ctx)
	if txErr != nil {
		return "", clitokens.Token{}, fmt.Errorf("devicecodes: begin tx: %w", txErr)
	}

	defer func() {
		if err == nil {
			return
		}

		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			slog.WarnContext(ctx, "devicecodes: redeem rollback failed", "error", rbErr)
		}
	}()

	row, readErr := readDeviceCodeForUpdate(ctx, tx, id)
	if readErr != nil {
		return "", clitokens.Token{}, readErr
	}

	if valErr := validateRedeemable(&row); valErr != nil {
		return "", clitokens.Token{}, valErr
	}

	plain, tokenRow, err = issueToken(ctx, tx, &row)
	if err != nil {
		return "", clitokens.Token{}, err
	}

	if commitErr := tx.Commit(ctx); commitErr != nil {
		err = fmt.Errorf("devicecodes: tx commit: %w", commitErr)

		return "", clitokens.Token{}, err
	}

	return plain, tokenRow, nil
}

// readDeviceCodeForUpdate locks and reads the device_codes row for redemption.
func readDeviceCodeForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID) (DeviceCode, error) {
	var row DeviceCode

	queryErr := tx.QueryRow(
		ctx,
		`SELECT id, device_code_hash, user_code, client_name, expires_at,
		        approved_at, approved_user_id, approved_token_name, denied_at
		 FROM device_codes WHERE id = @id FOR UPDATE`,
		pgx.NamedArgs{"id": id},
	).Scan(
		&row.ID, &row.DeviceCodeHash, &row.UserCode, &row.ClientName, &row.ExpiresAt,
		&row.ApprovedAt, &row.ApprovedUserID, &row.ApprovedTokenName, &row.DeniedAt,
	)
	if queryErr != nil {
		if errors.Is(queryErr, pgx.ErrNoRows) {
			return DeviceCode{}, ErrNotFound
		}

		return DeviceCode{}, fmt.Errorf("devicecodes: tx select: %w", queryErr)
	}

	return row, nil
}

// validateRedeemable reports whether a locked device_codes row may be redeemed.
func validateRedeemable(row *DeviceCode) error {
	switch {
	case row.ExpiresAt.Before(time.Now()):
		return ErrExpired
	case row.DeniedAt != nil:
		return ErrAlreadyDenied
	case row.ApprovedAt == nil || row.ApprovedUserID == nil:
		return ErrNotApproved
	}

	return nil
}

// issueToken mints a CLI token for an approved device code and deletes the device_codes row.
func issueToken(ctx context.Context, tx pgx.Tx, row *DeviceCode) (string, clitokens.Token, error) {
	plain, hash, genErr := clitokens.Generate()
	if genErr != nil {
		return "", clitokens.Token{}, fmt.Errorf("devicecodes: generate token: %w", genErr)
	}

	tokenName := ""
	if row.ApprovedTokenName != nil {
		tokenName = *row.ApprovedTokenName
	}

	newID := uuid.Must(uuid.NewV7())

	tokenRow := clitokens.Token{
		ID:        newID,
		UserID:    *row.ApprovedUserID,
		TokenHash: hash,
		Name:      tokenName,
	}

	if insErr := tx.QueryRow(
		ctx,
		`INSERT INTO cli_tokens (id, user_id, token_hash, name)
		 VALUES (@id, @user_id, @token_hash, @name)
		 RETURNING created_at, last_used_at`,
		pgx.NamedArgs{
			"id":         newID,
			"user_id":    *row.ApprovedUserID,
			"token_hash": hash,
			"name":       tokenName,
		},
	).Scan(&tokenRow.CreatedAt, &tokenRow.LastUsedAt); insErr != nil {
		return "", clitokens.Token{}, fmt.Errorf("devicecodes: tx insert token: %w", insErr)
	}

	if _, delErr := tx.Exec(
		ctx,
		`DELETE FROM device_codes WHERE id = @id`,
		pgx.NamedArgs{"id": row.ID},
	); delErr != nil {
		return "", clitokens.Token{}, fmt.Errorf("devicecodes: tx delete: %w", delErr)
	}

	return plain, tokenRow, nil
}

// PurgeExpired removes rows whose expires_at is more than PurgeOlderThan
// in the past. Called opportunistically from Create.
func PurgeExpired(ctx context.Context) error {
	_, err := database.Pool.Exec(ctx,
		`DELETE FROM device_codes WHERE expires_at < now() - @grace::interval`,
		pgx.NamedArgs{"grace": PurgeOlderThan.String()})
	if err != nil {
		return fmt.Errorf("devicecodes: purge expired: %w", err)
	}

	return nil
}
