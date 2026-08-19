#!/usr/bin/env bash
# Fail if anything that looks like a real credential is tracked in this repo.
#
# The reference implementation this project was ported from carried live pre-auth
# keys in plaintext .env files and shell scripts. This check exists so that class of
# mistake cannot be repeated here.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

# Only tracked files matter: .env, data/ and bin/ are gitignored and may legitimately
# hold real keys on a developer's machine.
# Read into an array the long way: macOS ships bash 3.2, which has no mapfile.
files=()
while IFS= read -r tracked; do
  files+=("$tracked")
done < <(git ls-files)

# Placeholders and test fixtures are keys by shape but not by value. Anything listed
# here must be obviously fake to a human reader.
allowed_values=(
  'tskey-auth-example'
  'tskey-auth-fromfile'
  'tskey-auth-secret'
  'tskey-auth-topsecret'
  'tskey-auth-bad'
  'tskey-auth-old'
  'tskey-auth-x'
  'tskey-auth-demo'
  'tskey-auth-verifyprobe'
  'REPLACE_WITH_PREAUTH_KEY'
  'REPLACE_ME'
)

# A real Tailscale/Headscale pre-auth key is a long opaque string. The suffix
# threshold is deliberately low so the allowlist above is what does the work: a
# human has to look at a value and declare it fake.
#
# The `tskey-` prefix alone is not enough. The Headscale deployment this client
# targets issues bare 48-character hex keys with no prefix at all — that is what
# the reference implementation carried in plaintext — so opaque values assigned to
# an auth-key field are matched by name as well as by shape. Patterns are matched
# case-insensitively.
patterns=(
  'tskey-[a-z]+-[a-z0-9]{6,}'                                  # pre-auth / API keys
  'auth[-_]?key["'"'"']?[[:space:]]*[:=][[:space:]]*["'"'"']?[a-z0-9+/=_-]{24,}'
  'nodekey:[0-9a-f]{64}'                                       # node private keys
  'privkey:[0-9a-f]{64}'
  'private_?key["'"'"']?[[:space:]]*[:=][[:space:]]*["'"'"']?[a-z0-9+/]{43}='  # WireGuard keys
  'eyJ[a-z0-9_-]{10,}\.[a-z0-9_-]{10,}\.[a-z0-9_-]+'           # JWTs
)

hits=()
for pattern in "${patterns[@]}"; do
  while IFS= read -r hit; do
    [[ -z "$hit" ]] && continue

    value=$(printf '%s' "$hit" | sed -E 's/^[^:]*:[0-9]+://')
    skip=0
    for allowed in "${allowed_values[@]}"; do
      if [[ "$value" == *"$allowed"* ]]; then
        skip=1
        break
      fi
    done
    [[ $skip -eq 1 ]] && continue

    # Fixture keys are one hex digit repeated 64 times; a real captured key never is.
    # Recognising the shape keeps the allowlist from growing a line per fixture peer.
    keys=$(printf '%s' "$hit" | grep -oE '(nodekey|privkey):[0-9a-f]{64}' || true)
    if [[ -n "$keys" ]]; then
      synthetic=1
      while IFS= read -r key; do
        hex="${key#*:}"
        if [[ -n "${hex//${hex:0:1}/}" ]]; then
          synthetic=0
        fi
      done <<<"$keys"
      [[ $synthetic -eq 1 ]] && continue
    fi

    hits+=("SECRET: $hit")
  done < <(grep -HniE "$pattern" "${files[@]}" 2>/dev/null || true)
done

# Fixture files are real captures, so they get an explicit shape check rather than
# relying on the patterns above.
while IFS= read -r file; do
  if grep -qE '"PrivateKey"|"NodeKeyPrivate"' "$file" 2>/dev/null; then
    hits+=("SECRET: $file contains a private key field")
  fi
done < <(printf '%s\n' "${files[@]}" | grep -E 'testdata/.*\.json$' || true)

# Files that must never be tracked at all, no matter their contents.
while IFS= read -r file; do
  case "$file" in
    *.env | */.env | .tailscale.env | *tailscaled.state | configs/config.yaml | configs/node.json)
      hits+=("SECRET: $file must not be tracked")
      ;;
  esac
done < <(printf '%s\n' "${files[@]}")

if [[ ${#hits[@]} -gt 0 ]]; then
  # A single line can match several patterns; report it once.
  printf "%s\\n" "${hits[@]}" | sort -u >&2
  echo >&2
  echo "check-no-secrets: refusing to proceed. Move the value into an untracked .env" >&2
  echo "and commit only a placeholder in the .example file." >&2
  exit 1
fi

echo "check-no-secrets: no credentials found in ${#files[@]} tracked files"
