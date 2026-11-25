AES_KEY=$(openssl rand -base64 32)

RESPONSE=$(curl -sS \
  "https://cloudkms.googleapis.com/v1/projects/aegis-517221/locations/global/keyRings/dlp-keyring/cryptoKeys/dlp-key:encrypt" \
  -H "Authorization: Bearer $(gcloud auth application-default print-access-token)" \
  -H "Content-Type: application/json" \
  -d "$(jq -n --arg key "$AES_KEY" '{plaintext: $key}')")

echo "$RESPONSE" | jq 'if .ciphertext then {status: "success"} else . end'

WRAPPED_KEY=$(echo "$RESPONSE" | jq -r '.ciphertext // empty')

if [ -z "$WRAPPED_KEY" ]; then
    echo "Wrapping failed. Inspect the error above."
else
    echo "Wrapped key created successfully."
fi

echo "DLP_WRAPPED_KEY=$WRAPPED_KEY" >> orchestrator/.env
