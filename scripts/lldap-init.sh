#!/bin/sh
set -eu

LLDAP_HTTP_URL="${LLDAP_HTTP_URL:-http://lldap:17170}"
LLDAP_ADMIN_USER="${LLDAP_ADMIN_USER:-admin}"
LLDAP_BIND_PASSWORD="${LLDAP_BIND_PASSWORD:-osknow_lldap_dev_pass}"
LLDAP_ADMIN_GROUP="${LLDAP_ADMIN_GROUP:-osknow_admin}"
LLDAP_DEV_ADMIN_PASS="${LLDAP_DEV_ADMIN_PASS:-Admin@123456}"
LLDAP_DEV_USER_PASS="${LLDAP_DEV_USER_PASS:-Cliente@123456}"

echo "[lldap-init] Aguardando LLDAP responder em ${LLDAP_HTTP_URL}..."
TOKEN=""
for i in $(seq 1 30); do
  LOGIN_PAYLOAD=$(jq -nc --arg u "$LLDAP_ADMIN_USER" --arg p "$LLDAP_BIND_PASSWORD" '{username:$u,password:$p}')
  RESP=$(curl -sS -X POST "${LLDAP_HTTP_URL}/auth/simple/login" \
    -H "Content-Type: application/json" \
    -d "$LOGIN_PAYLOAD" 2>/dev/null || true)
  TOKEN=$(echo "$RESP" | jq -r '.token // empty' 2>/dev/null || true)
  if [ -n "$TOKEN" ]; then
    break
  fi
  sleep 1
done

if [ -z "$TOKEN" ]; then
  echo "[lldap-init] ERRO: não foi possível autenticar no LLDAP após 30s" >&2
  exit 1
fi

graphql() {
  QUERY_JSON="$1"
  curl -sS -X POST "${LLDAP_HTTP_URL}/api/graphql" \
    -H "Authorization: Bearer ${TOKEN}" \
    -H "Content-Type: application/json" \
    -d "$QUERY_JSON"
}

get_group_id() {
  GNAME="$1"
  graphql '{"query":"{ groups { id displayName } }"}' \
    | jq -r --arg name "$GNAME" '.data.groups[]? | select(.displayName == $name) | .id' \
    | head -n 1
}

ensure_group() {
  GNAME="$1"
  GID=$(get_group_id "$GNAME")
  if [ -n "$GID" ]; then
    echo "[lldap-init] Grupo '${GNAME}' já existe (id=${GID})" >&2
    echo "$GID"
    return 0
  fi
  MUTATION=$(jq -nc --arg name "$GNAME" \
    '{query:"mutation($name: String!) { createGroup(name: $name) { id displayName } }", variables:{name:$name}}')
  GID=$(graphql "$MUTATION" | jq -r '.data.createGroup.id // empty')
  if [ -z "$GID" ]; then
    GID=$(get_group_id "$GNAME")
  fi
  echo "[lldap-init] Grupo '${GNAME}' garantido (id=${GID})" >&2
  echo "$GID"
}

ensure_user() {
  UID_NAME="$1"
  EMAIL="$2"
  DISPLAY_NAME="$3"
  PASSWORD="$4"

  EXISTS=$(graphql '{"query":"{ users { id } }"}' \
    | jq -r --arg id "$UID_NAME" '.data.users[]? | select(.id == $id) | .id' \
    | head -n 1)

  if [ -z "$EXISTS" ]; then
    MUTATION=$(jq -nc \
      --arg id "$UID_NAME" \
      --arg email "$EMAIL" \
      --arg displayName "$DISPLAY_NAME" \
      '{query:"mutation($user: CreateUserInput!) { createUser(user: $user) { id } }", variables:{user:{id:$id,email:$email,displayName:$displayName}}}')
    graphql "$MUTATION" >/dev/null
    echo "[lldap-init] Usuário '${UID_NAME}' criado (${EMAIL})"
  else
    echo "[lldap-init] Usuário '${UID_NAME}' já existe"
  fi

  /app/lldap_set_password \
    --base-url "${LLDAP_HTTP_URL}" \
    --token "${TOKEN}" \
    --username "${UID_NAME}" \
    --password "${PASSWORD}" >/dev/null
  echo "[lldap-init] Senha sincronizada para '${UID_NAME}'"
}

ensure_membership() {
  UID_NAME="$1"
  GID="$2"
  MUTATION=$(jq -nc \
    --arg userId "$UID_NAME" \
    --argjson groupId "$GID" \
    '{query:"mutation($userId: String!, $groupId: Int!) { addUserToGroup(userId: $userId, groupId: $groupId) { ok } }", variables:{userId:$userId,groupId:$groupId}}')
  graphql "$MUTATION" >/dev/null || true
  echo "[lldap-init] Usuário '${UID_NAME}' garantido no grupo id=${GID}"
}

ADMIN_GROUP_ID=$(ensure_group "${LLDAP_ADMIN_GROUP}")
ensure_user "admin.gotryx" "admin@gotryx.local" "Admin GoTryx" "${LLDAP_DEV_ADMIN_PASS}"
ensure_membership "admin.gotryx" "${ADMIN_GROUP_ID}"
ensure_user "cliente.gotryx" "cliente@gotryx.local" "Cliente GoTryx" "${LLDAP_DEV_USER_PASS}"

echo "[lldap-init] Provisionamento idempotente concluído com sucesso."
