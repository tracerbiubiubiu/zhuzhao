# zhuzhao 备份与恢复（2026-11-12版本维护对齐）

> 本页命令从主仓根目录执行。策略表描述部署模板与演练能力，不证明某台机器已启用备份；先检查实际 Compose、挂载、归档配置、最近成功日志及可恢复性。恢复优先在独立实例验证，覆盖原库只在确认目标、备份和停写窗口后进行。

## 策略

当前模板为PG18，归档路径`/wal18_archive`、逻辑卷`wal18_archive`（默认project下实际名为`zhuzhao_wal18_archive`，以Mounts为准）。PG15原卷/归档不能作为PG18物理基备/WAL使用。先从备份元信息确认主版本，不能仅看当前容器名；逻辑跨major恢复与回退见[数据契约](../design/component-upgrade-data-contract.md)。本轮仅证明新版本逻辑恢复及单段WAL归档，完整PITR仍属G05首次生产硬门。

| 层 | 机制 | 频率 | 保留 |
|---|------|------|------|
| 逻辑备份 | `pg_dump -Fc`（pgbackup 侧车，每日 02:00） | 每日 | 14 份（`RETAIN_COUNT` 可调） |
| 增量 | WAL 归档（postgres `archive_mode=on`，`archive_timeout=300s`） | 持续 | 随 `wal18_archive` 卷 |
| 对象存储 | `rclone sync` 主→备（rustfs-mirror 侧车，phase5 S5/B5-5） | `MIRROR_INTERVAL`（dev 1h；**RPO=周期**，附件场景日级可接受——显式登记不默认） | `--backup-dir` 天目录 14 个（`RETAIN_COUNT`）+ 目标桶**版本化**（RustFS 实测支持） |
| 审计 JSONL | `audit_archive` 导出目录的专属卷；单独离线备份 | 按实际归档/备份窗口执行，本批不新增调度 | 本地文件按 mtime 保留 395 天（默认）；离线副本另行登记保留/销毁策略 |

备份卷：`backups`（pg_dump 产物 zh-*.dump）、`wal18_archive`（WAL 归档，pgbackup 只读挂载）。

归档前确认 PostgreSQL 运行用户可写归档卷，且卷内支持硬链接。随 Compose 部署 `deployments/backup/archive-wal.sh`。脚本在卷内同步临时文件后用硬链接发布最终段名，并同步目录。同名重试会核对完整内容，只有内容相同且同步成功才返回成功。同名内容不同（包括旧版残段）会保留归档并返回失败，PostgreSQL 将继续重试。遇此情况应核实集群与时间线，保全冲突文件后再处理，并监控 `pg_wal` 可用空间。

## 审计 JSONL 持久化与离线恢复（2026-11-07）

`AuditArchiveJob.Handle`（`internal/service/audit_archive.go`）将过期的 `audit_logs`、
`policy_evaluation_logs` 单批导出为**普通 JSONL**，文件 `Sync` 成功后删除同批 DB 行。
这些文件不在后续 `pg_dump` 中，也不属于 RustFS 附件桶，必须独立备份。
生产 Compose 的 `app_archive`、test Compose 的 `zt_app_archive` 均挂到
`/app/data/archive`；实际卷名随 Compose project 前缀生成，以容器 Mounts 为准。
镜像预建目录归属 `33333:33333`，新命名卷使用 Docker 默认 copy-up 保留该归属，
无需把目录放宽到 777。已有宿主/卷数据或自定义运行用户需先核归属与写权限。

默认 `audit.archive.out_dir=data/archive`，容器工作目录 `/app`。如果通过
`APP_AUDIT_ARCHIVE_OUT_DIR` 覆盖目录，须同步调整挂载目标、备份路径和恢复路径；
否则实际产物仍可能落入容器写层。native 进程用启动日志中的绝对目录为准，
不能把宿主目录当成 Docker named volume。新增挂载只在 app **重建**后生效；
重建前先备份原容器写层内的既有文件，再迁移到新卷，禁止直接删除原容器。

### 备份与 fresh 卷恢复

先停实际归档写入方：app 进程内 ticker 和 taskrunner 回调均不能在快照期间写入。
可在维护窗口停止 app，使用实际部署的 `-f`/`-p`/env 组合；本批不会自动停止或重建环境。
以下使用已在场 PostgreSQL 镜像的 GNU tar，源卷只读挂载，不安装包或增加常驻服务。
归档含个人信息，产物保存在受限本地目录，随备份一起保存 SHA256 与文件
`SHA/条数/UID/GID/mode/mtime` 清单；不上传到未登记的目的地。

```sh
set -eu
# 设置实际容器名（test 对应 zt-app、zt-postgres）及已存在的受保护本地目录
archive_app=zhuzhao-app
archive_pg=zhuzhao-postgres
archive_backup=/protected/local/audit-archive-YYYYMMDD.tar
archive_volume="$(docker inspect "$archive_app" --format \
  '{{range .Mounts}}{{if eq .Destination "/app/data/archive"}}{{.Name}}{{end}}{{end}}')"
archive_tar_image="$(docker inspect "$archive_pg" --format '{{.Image}}')"
test -n "$archive_volume" # 无 named volume 时先处理旧写层数据，勿导出空卷
umask 077

# 源卷只读，PAX 保留纳秒 mtime 与数字 UID/GID；GNU tar 要先核版本
docker run --rm --network none --read-only --entrypoint tar \
  "$archive_tar_image" --version
docker run --rm --network none --read-only --user 33333:33333 \
  --mount "type=volume,src=$archive_volume,dst=/archive,readonly" \
  --entrypoint tar "$archive_tar_image" \
  --format=pax --numeric-owner -cpf - -C /archive . > "$archive_backup"
# 上一命令须 exit 0，再记哈希并核对清单，不能仅以 tar 文件存在判断成功
shasum -a 256 "$archive_backup"

# 只恢复到新建空卷，先核对备份哈希；恢复容器临时 root 用于保留所有者
archive_restore_volume=zhuzhao-archive-restore-YYYYMMDD
if docker volume inspect "$archive_restore_volume" >/dev/null 2>&1; then
  echo "恢复卷已存在，请改用未占用名称" >&2
  exit 1
fi
docker volume create "$archive_restore_volume"
docker run --rm -i --network none --read-only --user 0:0 \
  --mount "type=volume,src=$archive_restore_volume,dst=/archive" \
  --entrypoint tar "$archive_tar_image" --same-owner -xpf - -C /archive \
  < "$archive_backup"
```

恢复后以 app 实际用户核 JSONL 可逐行解析、条数/哈希与清单一致、UID/GID/mode/mtime
保持，再在维护窗口显式把 app 指向恢复卷并验证。保留原卷供回退，勿在原卷上覆盖试恢复。
本次所用 Docker 的 `docker cp` 默认 tar 流把文件所有者改成 root、mtime 截断到秒，
隔离负向演练已检出；
需保真时使用上面的 PAX 路径。生产首次接卷前的旧写层文件，同样须在停写后以
PAX/数字所有者保真迁移并核对，不能以新增空卷遮住尚未备份的文件。

### 保留范围与验证边界

- DB 默认保留 180 天、单批 5000 行；文件默认保留 395 天。现有清理器仅扫描
  `out_dir` **顶层 `.jsonl` 文件的 mtime**，不按文件名日期，不递归，不清理离线 tar；
  恢复时重置 mtime 会改变清理时间。离线副本的期限、责任人与销毁方式需另行登记，
  不因本批加卷而自动轮转。卷仍在同宿主机，不能等同异机备份。
- 应用 `cron_enabled=false` 只关闭进程内 ticker；taskrunner 的 manual/cron 作业定义
  仍须独立核对。本批不启用作业、不改保留天数；`task_runs` / `execution_logs`
  的永久保留不在此次归档范围。
- 2026-11-07 独立 PG（81 份真实迁移）+ 自有卷演练：真实 service 导出 3+2 条合成过期行，
  DB 各保留 1 条新行；容器替换及 PAX 备份→fresh 卷恢复后，JSONL 解析/条数/SHA、
  UID/GID/mode/纳秒 mtime 一致。仅合成夹具验证 400 天旧 mtime 文件删除，
  1 天新 mtime 的旧文件名、非 JSONL 和子目录文件保留。常驻 dev/test 未应用或触发归档；
  当前环境实际备份是否启用，仍须按运行容器与日志核验，不能从本策略表推定。

## 恢复步骤（pg_dump → 全量恢复）

```sh
# Bash执行并启用管道失败传播；确认备份在独立恢复实例验证过
set -euo pipefail
# 0. 前置核验（毁库前必做）：备份归档可读
docker exec zhuzhao-pgbackup pg_restore -l /backups/zh-YYYYMMDD.dump

# 1. 停写
docker compose -f deployments/docker-compose.yaml stop app

# 2. 清库重建
docker compose -f deployments/docker-compose.yaml exec postgres \
  psql -U zhuzhao -d postgres -c "DROP DATABASE zhuzhao;" -c "CREATE DATABASE zhuzhao OWNER zhuzhao;"

# 3. 恢复（管道退出码用 pipefail 检查）
docker exec zhuzhao-pgbackup cat /backups/zh-YYYYMMDD.dump | \
  docker compose -f deployments/docker-compose.yaml exec -T postgres \
  pg_restore -U zhuzhao -d zhuzhao --no-owner --role=zhuzhao

# 4. 起栈抽验（/health/ready + 登录 + 关键表计数与毁库前基线比对）
docker compose -f deployments/docker-compose.yaml start app
```

> **迁移记账随库走**：恢复后先核 `schema_migrations` 的版本/dirty 与目标代码。版本一致且 clean 无需重放；恢复库较旧时，备份并按目标版本正常前滚迁移。不要删记账表、盲目 force 或重新执行历史建表 SQL。正常 migrate 会读取版本跳过已应用迁移，不能笼统说再次调用必因对象存在失败。

## PITR（WAL 时点恢复）

> **⚠ 2026-09-14 实测勘误**：PITR 的基准备份必须是**物理基备（`pg_basebackup`）**——
> `pg_dump` 是逻辑导出，恢复出的集群 LSN 与原库 WAL 时间线不接续，**不能用归档 WAL
> 回放**（activelist 侧 backup/README.md 的蓝本同此误，已同步勘误）。
> 物理基备做法：

当前PG18的PITR准备顺序如下，**不是已交付的自动恢复脚本**：

1. 从物理基备元信息确认`PG_VERSION=18`、源集群system identifier、timeline和起止LSN，验证完整基备和连续WAL链；镜像使用[组件清单](../../deployments/component-lock.json)中相同主版本的固定PG制品。旧PG15物理备份必须用匹配PG15镜像恢复，不能挂给PG18。
2. 在独立恢复实例/新卷准备完整基备，PG18镜像挂载父目录`/var/lib/postgresql`，其实际PGDATA为`/var/lib/postgresql/18/docker`。不挂仍在写入的原PGDATA，不用当前生产容器代替恢复实例。
3. 在副本配置`recovery.signal`、只读WAL来源、`restore_command='cp /wal18_archive/%f %p'`、目标时刻和恢复结束行为；核对实际UID/GID、表空间、目录权限及准确归档卷，不复用PG15的旧`wal_archive`卷。
4. 隔离启动后观察WAL连续回放与目标时刻，核业务行/LSN及目标前后边界，再制定停写与受控切换方案；未到达目标不能标成功。完整basebackup+WAL链演练须另交G05收据。

设置以[PostgreSQL18官方PITR手册](https://www.postgresql.org/docs/18/continuous-archiving.html)为准。下列2026-09-14结果只属当时PG15演练，保留证据含义，不将其旧镜像/路径命令混作当前PG18操作入口。

> 实测（2026-09-14）：T1 插行→基备→T2 插行，回放至 T1/T2 之间目标时刻——
> T1 行在、T2 行不在，`recovery stopping before commit … <T2 时刻>` 精确命中。
> 基备解包坑：卷根必须=数据目录根（勿多套一层）；`recovery.signal` 须手建；
> 解包后归属须匹配实际 postgres 运行用户（当次演练 uid 999，不能对所有镜像硬编码）。

## 注意

- 备份失败**不静默**：pgbackup 日志可见（`docker compose logs pgbackup`）；失败当日每 10 分钟自动重试、失败日不轮转、成功才标记当日完成；
- **常见失败根因**：postgres 未运行（pg_dump 报 `could not translate host name "postgres"`）——postgres 已配 `restart: unless-stopped` 自愈；手工停库则备份持续重试失败直至库恢复，属预期；
- `backups` / `wal18_archive` 卷建议纳入宿主机级外部备份（卷快照/同步），防单机盘损；
- 保留期调整：`RETAIN_COUNT`（份数，默认 14）。

## 对象存储备份与恢复（B5-5，2026-10-20）

### 形态

`rustfs-mirror`侧车使用[受控rclone1.76.0/Go1.27.4镜像](tools/rclone.md)，由当前Compose构建；主RustFS由app依赖常驻，备实例和mirror须显式以`--profile storage`启用。上游旧镜像仅保留比较记录：
`rclone sync` 主实例桶 → `rustfs-backup` 备实例桶 + **双 重删除保护**——① `--backup-dir` 归档前缀
（被覆盖/删除对象移入 `backup-archive/<桶>-<日期>/`，天目录按名序轮转保留 `RETAIN_COUNT` 个）；
② 目标桶**版本化**（RustFS 实测支持 `PutBucketVersioning`，脚本启动幂等启用——失败仅 WARN
不阻断，①仍兜底）。失败不静默（ERROR 日志 + 不写 last-success；对齐 pgbackup 三日假备份教训）。
remote 经 `RCLONE_CONFIG_SRC_* / DST_*` env 注入（无配置文件）。**RPO = 同步周期**
（`MIRROR_INTERVAL`，dev 默认 3600s；无 WAL 类日志可 ship，PITR 不可得——05 号 §7 显式登记）。
升级触发（05 §7 拍板 #5）：跨主机目标就位 / 量级上来 → 切服务端桶复制 + 双端版本化（A 形态）。

### 恢复步骤（单对象/前缀回填）

```sh
# 从备实例回搬（容器内 remote 已配好）：
docker exec zhuzhao-rustfs-mirror rclone copy "dst:zhuzhao/<前缀>/" "src:zhuzhao/<前缀>/"
# 若目标侧已被 sync 归档走（主侧删过、备侧移入归档天目录），从归档取：
docker exec zhuzhao-rustfs-mirror rclone copy \
  "dst:backup-archive/zhuzhao-YYYY-MM-DD/<前缀>/" "src:zhuzhao/<前缀>/"
# 整桶灾后重建：rclone sync dst:zhuzhao src:zhuzhao（方向反转，先停 app 写）
```

### 演练记录（2026-10-20 dev 栈实测，五步全过）

1. **全量同步**：侧车首启 22 对象全量 + `rclone check` **24 matching / 0 differences**（哈希级）；
2. **增量**：新写 `drill/restore-*.txt` → sync → 备侧在位；
3. **损→恢**：主侧删该对象 → `rclone copy dst→src` 回搬 → 内容字节一致（`drill-payload-*`）；
4. **删除保护**：主侧再删 → sync → 对象落入 `backup-archive/zhuzhao-2026-10-20/`（归档可取回）；
5. **DB↔对象联合对账**（负向演示）：
   ```sh
   diff <(docker exec zhuzhao-dev-postgres psql -U zhuzhao -d zhuzhao -At \
     -c "SELECT object_key FROM file_objects WHERE status='confirmed' AND bucket='zhuzhao' ORDER BY 1;") \
        <(docker exec zhuzhao-rustfs-mirror rclone lsf src:zhuzhao --recursive --files-only | sort)
   ```
   实测双向检出：DB-only = 引用悬空（旧库快照+新桶场景可查；pending 态未上传属正常瞬态，
   对账引用集应以 `confirmed` 为准）、桶-only = 无主对象（GC 域）。

### 注意（对象面）

- 演练残留：`dst:backup-archive/zhuzhao-2026-10-20/` 含演练对象（dev 栈，随天目录轮转自然过期）；
- 主RustFS常驻不代表备份已启用；未带`--profile storage`启动rustfs-backup/rustfs-mirror时备份仍不在位，必须核实际最近成功与可恢复性；
- 版本化使 `rclone sync` 在备侧产生历史版本（叠加归档双重占空间）——空间水位纳入日常巡检。

## 2026-11-17单目标release的代表恢复入口

本批已在独占同机资源完成PG实际逻辑恢复、JSONL与代表对象恢复并通过组合复验，见[正式修复报告](https://github.com/tracerbiubiubiu/zhuzhao/blob/8139ba43b4b8b0401a52437fabfc6937ed2edbfa/docs/review/reports/audit-baseline-repair-2026-11-17.md)；不代表异机、PITR或跨媒体一致快照恢复，真实备份目标仍须在启用前绑定。

F4只按一种受审部署组合验证恢复，不新建备份平台。独立Docker卷/同机备RustFS只隔离误删；宿主机或磁盘损坏仍可能同时影响主数据和备份，因此不是独立故障域。正式启用前须绑定异机/受保护备份目标、操作者和窗口。主仓单例限制不会保护DB行已迁出的JSONL，也不会替代对象/元数据联合恢复。

操作者先记录准确代码/镜像、源卷/目录、停写边界、DB/对象/JSONL清单及哈希；在本批专属新实例/新卷操作，不连接共享dev/zt，不复用E000001做人工冒烟。按本页步骤依次执行，每步都核对结果。

1. 按“恢复步骤（pg_dump → 全量恢复）”还原逻辑DB，核对代表引用和条数。
2. 按“审计 JSONL 持久化与离线恢复”导出 JSONL 的只读备份，再按该节恢复到新卷，核对逐文件哈希、条数、所有者与mtime。
3. 先按对象存储同步步骤，把代表头像和附件从主桶备份到备桶并确认到位。模拟主桶对象丢失，暂停业务写入和主到备同步，再按“恢复步骤（单对象/前缀回填）”从备桶把对象写回原键，核对字节、ETag、`file_objects` 和通过代理实际读取的结果。

对象、DB、JSONL原卷保留，确认组合可恢复前不切真实写主。

回填对象所用endpoint/Host须与当前签名配置一致；关闭业务写入和mirror的主→备同步后才做反向恢复，防恢复中再次覆盖备份。操作者记录结果时，区分“已有工具可运行”“此候选在隔离资源代表恢复通过”“真实目标恢复已通过”三种状态，并写明实际验证的是哪一种；本机合成演练不冒称异机生产恢复完成。配置/私有地址、真实凭据及全量备份留受审本地材料，正式结论只保留材料ID/摘要和未覆盖项。
