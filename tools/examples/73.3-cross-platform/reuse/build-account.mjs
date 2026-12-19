// 字节账：同一份共享逻辑按「一份共享 + 2 个薄壳」和「两端各复制一份」两种组织摆放，
// 分别量仓库源码字节、按文件独立 gzip 合计、两个 App 各自的产物 gzip 字节、改一条规则的落点文件数。
import fs from 'node:fs';
import path from 'node:path';
import zlib from 'node:zlib';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const logic = fs.readFileSync(path.join(here, 'domain-logic.js'));
const iosShell = fs.readFileSync(path.join(here, 'shells/ios-shell.js'));
const androidShell = fs.readFileSync(path.join(here, 'shells/android-shell.js'));

// 模拟两个端各自打包：产物 = 共享逻辑 + 本端薄壳，gzip -9
const bundle = (logicBuf, shellBuf) => Buffer.concat([logicBuf, Buffer.from('\n'), shellBuf]);
const gz = (buf) => zlib.gzipSync(buf, { level: 9 });

const iosBundle = bundle(logic, iosShell);
const androidBundle = bundle(logic, androidShell);

const org1 = {
  sourceBytes: logic.length + iosShell.length + androidShell.length,
  perFileGzip: gz(logic).length + gz(iosShell).length + gz(androidShell).length,
  iosArtifact: gz(iosBundle).length,
  androidArtifact: gz(androidBundle).length,
  filesToChange: 1,
};
const org2 = {
  sourceBytes: 2 * logic.length + iosShell.length + androidShell.length,
  perFileGzip: 2 * gz(logic).length + gz(iosShell).length + gz(androidShell).length,
  iosArtifact: gz(bundle(Buffer.from(logic), iosShell)).length,
  androidArtifact: gz(bundle(Buffer.from(logic), androidShell)).length,
  filesToChange: 2,
};

const sharedRate = (logic.length / org1.sourceBytes * 100).toFixed(1);
const out = {
  logic_bytes: logic.length,
  ios_shell_bytes: iosShell.length,
  android_shell_bytes: androidShell.length,
  app_count: 2,
  org1_shared_plus_shells: org1,
  org2_copied_per_platform: org2,
  delta: {
    source_bytes: org2.sourceBytes - org1.sourceBytes,
    source_kib: Number(((org2.sourceBytes - org1.sourceBytes) / 1024).toFixed(1)),
    per_file_gzip: org2.perFileGzip - org1.perFileGzip,
    app_artifact_total_org1: org1.iosArtifact + org1.androidArtifact,
    app_artifact_total_org2: org2.iosArtifact + org2.androidArtifact,
    app_artifact_delta: (org2.iosArtifact + org2.androidArtifact) - (org1.iosArtifact + org1.androidArtifact),
    files_to_change_delta: org2.filesToChange - org1.filesToChange,
  },
  reuse_rate_by_source_bytes_pct: { org1: Number(sharedRate), org2: 0 },
  same_name_functions_both_endpoints_pct: 100,
  extrapolation: { p3: 2 * logic.length, p4: 3 * logic.length, p6: 5 * logic.length },
};
console.log(JSON.stringify(out, null, 2));