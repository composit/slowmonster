(function () {
  const form = document.getElementById('register-form');
  if (!form) return;

  const errEl = document.getElementById('register-error');
  const csrfMeta = document.querySelector('meta[name="csrf-token"]');
  const csrfToken = csrfMeta ? csrfMeta.getAttribute('content') : '';

  function showError(msg) {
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
    pk.user.id = b64uDecode(pk.user.id);
    if (Array.isArray(pk.excludeCredentials)) {
      pk.excludeCredentials = pk.excludeCredentials.map(c => ({
        ...c,
        id: b64uDecode(c.id),
      }));
    }
    return pk;
  }

  function encodeCredential(c) {
    return {
      id: c.id,
      rawId: b64uEncode(c.rawId),
      type: c.type,
      response: {
        clientDataJSON: b64uEncode(c.response.clientDataJSON),
        attestationObject: b64uEncode(c.response.attestationObject),
        transports: typeof c.response.getTransports === 'function' ? c.response.getTransports() : [],
      },
    };
  }

  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    errEl.hidden = true;

    const name = document.getElementById('passkey-name').value.trim();
    if (!name) {
      showError('Name is required.');
      return;
    }

    try {
      const beginRes = await fetch('/passkeys/register/begin', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': csrfToken,
        },
        body: JSON.stringify({ name }),
      });
      if (!beginRes.ok) throw new Error(await beginRes.text());

      const opts = await beginRes.json();
      const pk = decodeOptions(opts);

      const cred = await navigator.credentials.create({ publicKey: pk });

      const finishRes = await fetch('/passkeys/register/finish', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': csrfToken,
        },
        body: JSON.stringify(encodeCredential(cred)),
      });
      if (!finishRes.ok) throw new Error(await finishRes.text());

      const out = await finishRes.json();
      window.location.assign(out.redirect || '/passkeys');
    } catch (err) {
      showError(err.message || 'Passkey registration failed');
    }
  });
})();
