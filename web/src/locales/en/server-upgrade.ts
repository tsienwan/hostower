// en 词典：应用升级说明的服务端文字。
const dict: Record<string, string> = {
  "{a} 不能从 {b} 直接升级到 {c}：{d!}": "{a} cannot be upgraded directly from {b} to {c}: {d!}",
  "从 1.x 升级到 2.x 时，第一次启动会自动迁移数据库，数据多时要几分钟，期间页面打不开；升级前建议先备份实例目录下的 data。": "When upgrading from 1.x to 2.x, the database is migrated automatically on first start; with lots of data this takes a few minutes, during which the page is unavailable. Back up data/ in the instance directory first.",
  "Redis 8 直接读取 7.x 的数据文件；升级前建议先备份实例目录下的 data。": "Redis 8 reads 7.x data files directly; back up data/ in the instance directory first.",
  "升级到 12.3 后，第一次启动会自动升级数据（MARIADB_AUTO_UPGRADE），之后不能退回旧版本；升级前建议先备份实例目录下的 data。": "After upgrading to 12.3 the data is upgraded automatically on first start (MARIADB_AUTO_UPGRADE), and there is no way back to the old version; back up data/ in the instance directory first.",
  "PostgreSQL 的大版本之间数据目录不兼容，17 和 18 不能直接换成 19：要用 pg_upgrade，或者先导出（pg_dumpall）再导入新装的 19。Hostower 不会自动做这一步。": "PostgreSQL data directories are not compatible across major versions, so 17 and 18 cannot simply be swapped for 19: use pg_upgrade, or export (pg_dumpall) and import into a fresh 19. Hostower does not do this step automatically.",
  "从 2.x 升级到 3.x 时，第一次启动会自动迁移数据库，期间页面打不开；升级后不能退回 2.x，升级前建议先备份名为 data 的卷。": "When upgrading from 2.x to 3.x, the database is migrated automatically on first start, during which the page is unavailable. There is no way back to 2.x afterwards; back up the volume named data first.",
};

export default dict;
