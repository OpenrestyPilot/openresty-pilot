#!/usr/bin/env bash
# 校验数据库迁移脚本的编号唯一性与命名格式。
#
# 迁移脚本由 internal/store/migrate.go 在启动时按版本号排序执行，版本号重复
# 会让控制面直接启动失败（V34、V35 曾各出现两个文件）。这个脚本把同样的约束
# 提前到提交与 CI 阶段，只依赖 POSIX 工具，不需要 Go 或数据库。
set -Eeuo pipefail

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
migrations_dir="$script_dir/../internal/store/migrations"

if [[ ! -d "$migrations_dir" ]]; then
  printf '找不到迁移目录：%s\n' "$migrations_dir" >&2
  exit 1
fi

status=0
count=0

while IFS= read -r path; do
  base=$(basename "$path")
  if [[ ! "$base" =~ ^V([0-9]+)__[A-Za-z0-9_]+\.sql$ ]]; then
    printf '命名不合法：%s（应形如 V<数字>__<描述>.sql）\n' "$base" >&2
    status=1
    continue
  fi
  count=$((count + 1))
done < <(find "$migrations_dir" -maxdepth 1 -type f -name '*.sql' | sort)

if [[ "$count" -eq 0 ]]; then
  printf '迁移目录中没有 .sql 文件：%s\n' "$migrations_dir" >&2
  exit 1
fi

duplicates=$(find "$migrations_dir" -maxdepth 1 -type f -name '*.sql' -exec basename {} \; \
  | sed -E 's/^V([0-9]+)__.*/\1/' | sort -n | uniq -d)

if [[ -n "$duplicates" ]]; then
  while IFS= read -r version; do
    files=$(find "$migrations_dir" -maxdepth 1 -type f -name "V${version}__*.sql" -exec basename {} \; | sort | tr '\n' ' ')
    printf '版本号重号：V%s 同时被 %s使用\n' "$version" "$files" >&2
  done <<< "$duplicates"
  status=1
fi

if [[ "$status" -ne 0 ]]; then
  printf '迁移脚本编号校验失败。\n' >&2
  exit 1
fi

printf '迁移脚本编号校验通过：%s 个脚本，版本号唯一。\n' "$count"