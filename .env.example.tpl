# For 1Password's `op run` only (other setups: see "Supplying the API key"
# in README.md). Copy to .env.tpl and fill in. Values can be op://
# references or literals.
UFI_HOST=https://<gateway-ip>
UFI_CERT_SHA256=<fingerprint>
UFI_API_KEY=op://<vault>/<item>/credential
