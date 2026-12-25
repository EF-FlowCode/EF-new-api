#!/usr/bin/env bash
# Exercised by scripts/docker-check.sh backup-test. Only throwaway MySQL instances
# share a network namespace with their own clients. No host port or credentials.
set -euo pipefail
export MSYS_NO_PATHCONV=1
: "${NEWAPI_SRC_VOLUME:?use scripts/docker-check.sh backup-test}"
old=new-api-backup-client:8.4.8
candidate=new-api-backup-client:8.4.13.1
server=mysql:8.4.8
prefix="newapi-backup-matrix-$(docker run --rm --network none alpine:3.20 cat /proc/sys/kernel/random/uuid)"
source_db="$prefix-source"
target_db="$prefix-target"
volume="$prefix-archive"
cleanup() {
  docker rm -fv "$source_db" "$target_db" >/dev/null 2>&1 || true
  docker volume rm "$volume" >/dev/null 2>&1 || true
}
trap cleanup EXIT
docker image inspect --format '{{.Id}} {{.RepoTags}}' "$old" "$candidate" "$server"
docker run --rm --network none "$candidate" sh -ec '
  rpm -q mysql-community-client mysql-community-client-plugins mysql-community-libs python3.11
  test "$(rpm -q --qf "%{VERSION}" mysql-community-client)" = 8.4.13.1
  python3.11 --version
  mysqlbinlog --version
  mysqldump --version
'
docker run --rm --network none -v "$NEWAPI_SRC_VOLUME:/src:ro" -w /src "$candidate" \
  python3.11 -B scripts/checks/release/backup-chain.test.py
docker volume create "$volume" >/dev/null
sql() {
  docker exec "$1" mysql --protocol=tcp -h127.0.0.1 -uroot -N -B -e "$2"
}
wait_for_mysql() {
  for _ in {1..90}; do
    if sql "$1" 'SELECT 1' >/dev/null 2>&1; then return; fi
    sleep 1
  done
  echo "MySQL did not start" >&2
  return 1
}
create_mysql() {
  docker run -d --name "$1" --network none -e MYSQL_ALLOW_EMPTY_PASSWORD=yes "$server" \
    --binlog-format=ROW --log-bin=drillbin >/dev/null
  wait_for_mysql "$1"
}
hash_db() {
  docker exec "$1" sh -ec 'set -o pipefail; mysqldump -uroot --single-transaction --set-gtid-purged=OFF --skip-comments --compact --skip-extended-insert --order-by-primary --hex-blob drill | sha256sum'
}
create_mysql "$source_db"
for collector in "$old" "$candidate"; do
  path="/chain/${collector##*:}"
  echo "Collector $collector, decoder $candidate"
  sql "$source_db" "DROP DATABASE IF EXISTS drill; CREATE DATABASE drill; USE drill; CREATE TABLE sample(id INT PRIMARY KEY, v VARBINARY(50)); INSERT INTO sample VALUES(1,0x0011AA); FLUSH BINARY LOGS"
  read -r first_file start _ <<<"$(sql "$source_db" 'SHOW BINARY LOG STATUS')"
  docker run --rm --network "container:$source_db" -v "$volume:/chain" "$collector" sh -ec '
    mkdir "$1"
    mysqldump -uroot -h127.0.0.1 --single-transaction --source-data=2 --set-gtid-purged=OFF --quick --routines --events --triggers --hex-blob --databases drill > "$1/snapshot.sql"
  ' sh "$path"
  sql "$source_db" "USE drill; INSERT INTO sample VALUES(2,0xABCD); FLUSH BINARY LOGS; UPDATE sample SET v=0x2222 WHERE id=1; FLUSH BINARY LOGS; INSERT INTO sample VALUES(3,0xFF)"
  read -r last_file cutoff _ <<<"$(sql "$source_db" 'SHOW BINARY LOG STATUS')"
  expected=$(hash_db "$source_db")
  sql "$source_db" "USE drill; INSERT INTO sample VALUES(4,0xBAD0); FLUSH BINARY LOGS"
  # Fetch three closed files remotely; the final one contains a row beyond cutoff.
  logs=()
  while read -r name _; do
    if [[ "$name" == "$first_file" || ${#logs[@]} -gt 0 ]]; then logs+=("$name"); fi
    if [[ "$name" == "$last_file" ]]; then break; fi
  done <<<"$(sql "$source_db" 'SHOW BINARY LOGS')"
  test "${#logs[@]}" = 3
  docker run --rm --network "container:$source_db" -v "$volume:/chain" "$collector" \
    mysqlbinlog -uroot -h127.0.0.1 --read-from-remote-server --raw --verify-binlog-checksum --result-file="$path/" "${logs[@]}"
  create_mysql "$target_db"
  docker run --rm --network none -v "$volume:/chain:ro" "$candidate" cat "$path/snapshot.sql" | docker exec -i "$target_db" mysql -uroot
  docker run --rm --network none -v "$volume:/chain:ro" -w "$path" "$candidate" \
    mysqlbinlog --verify-binlog-checksum --database=drill --start-position="$start" --stop-position="$cutoff" "${logs[@]}" | docker exec -i "$target_db" mysql -uroot drill
  test "$(hash_db "$target_db")" = "$expected"
  docker restart "$target_db" >/dev/null
  wait_for_mysql "$target_db"
  test "$(hash_db "$target_db")" = "$expected"
  test "$(sql "$target_db" 'SELECT GROUP_CONCAT(id ORDER BY id) FROM drill.sample')" = "1,2,3"
  echo "PASS $first_file:$start -> $last_file:$cutoff sha256=$expected"
  docker rm -fv "$target_db" >/dev/null
done
cleanup
trap - EXIT
test -z "$(docker ps -aq --filter "name=$prefix")"
test -z "$(docker volume ls -q --filter "name=$prefix")"
echo BACKUP_CLIENT_MATRIX_PASSED
