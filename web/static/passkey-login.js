(function () {
  const btn = document.getElementById('passkey-login-btn');
  if (!btn) return;

  const errEl = document.getElementById('passkey-login-error');
  const csrfMeta = document.querySelector('meta[name="csrf-token"]');
  const csrfToken = csrfMeta ? csrfMeta.getAttribute('content') : '';

  const params = new URLSearchParams(window.location.search);
  const next = params.get('next') || '';

  function withNext(path) {
    return next ? `${path}?next=${encodeURIComponent(next)}` : path;
  }

  function showError(msg) {
    if (!errEl) return;
    errEl.textContent = msg;
    errEl.hidden = false;
  }

  function b64uDecode(s) {
    s = s.replace(/-/g, '+').replace(/_/g, '/');
    const pad = s.length % 4;
    if (pad) s += '='.repeat(4 - pad);
    const bin = atob(s);
    const buf = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) buf[i] = bin.charCodeAt(i);
    return buf.buffer;
  }

  function b64uEncode(buf) {
    const bin = String.fromCharCode(...new Uint8Array(buf));
    return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  }

  function decodeOptions(opts) {
    const pk = opts.publicKey;
    pk.challenge = b64uDecode(pk.challenge);
    if (Array.isArray(pk.allowCredentials)) {
      pk.allowCredentials = pk.allowCredentials.map(c => ({
        ...c,
        id: b64uDecode(c.id),
      }));
    }
    return pk;
  }

  function encodeAssertion(c) {
    return {
      id: c.id,
      rawId: b64uEncode(c.rawId),
      type: c.type,
      response: {
        clientDataJSON: b64uEncode(c.response.clientDataJSON),
        authenticatorData: b64uEncode(c.response.authenticatorData),
        signature: b64uEncode(c.response.signature),
        userHandle: c.response.userHandle ? b64uEncode(c.response.userHandle) : null,
      },
    };
  }

  btn.addEventListener('click', async (e) => {
    e.preventDefault();
    if (errEl) errEl.hidden = true;

    try {
      const beginRes = await fetch(withNext('/passkeys/login/begin'), {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': csrfToken,
        },
      });
      if (!beginRes.ok) throw new Error(await beginRes.text());

      const opts = await beginRes.json();
      const pk = decodeOptions(opts);

      const cred = await navigator.credentials.get({ publicKey: pk });

      const finishRes = await fetch(withNext('/passkeys/login/finish'), {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': csrfToken,
        },
        body: JSON.stringify(encodeAssertion(cred)),
      });
      if (!finishRes.ok) throw new Error(await finishRes.text());

      const out = await finishRes.json();
      window.location.assign(out.redirect || '/');
    } catch (err) {
      showError(err.message || 'Passkey sign-in failed');
    }
  });
})();
