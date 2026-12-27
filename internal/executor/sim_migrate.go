package executor

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"strings"

	"github.com/tsienwan/hostower/internal/inventory"
)

// 模拟主机上的应用迁移：认得迁移的检查命令和各步命令，好在开发模式里把整个流程演示一遍。

var (
	simMigSrcRe     = regexp.MustCompile(`^echo '== compose'; cat ~/\.hostower/apps/([a-z0-9-]+)/compose\.yaml`)
	simMigDstRe     = regexp.MustCompile(`^echo '== docker'; .*if \[ -e ~/\.hostower/apps/([a-z0-9-]+) \]`)
	simMigScanRe    = regexp.MustCompile(`ssh-keyscan -T 8 -t ed25519 -p \d+ (\S+) `)
	simMigUndoRe    = regexp.MustCompile(`^\[ -e ~/\.hostower/apps/([a-z0-9-]+)/\.migrating \] \|\| exit 0;`)
	simMigKeygenRe  = regexp.MustCompile(`^command -v ssh >/dev/null 2>&1 && command -v ssh-keygen .* -C (hostower-(?:migrate|backup-copy)-[A-Za-z0-9._-]+) `)
	simMigUpRe      = regexp.MustCompile(`^cd ~/\.hostower/apps/([a-z0-9-]+) && docker compose -p [a-z0-9-]+ up -d --wait`)
	simMigMarkRe    = regexp.MustCompile(`cd ~/\.hostower/apps/([a-z0-9-]+) && printf '%s\\n' '(\{[^']*\})' > app\.json$`)
	simMigCleanRe   = regexp.MustCompile(`rm -f ~/\.hostower/apps/([a-z0-9-]+)/\.migrating$`)
	simMigPullRe    = regexp.MustCompile(`^ssh -F /dev/null -i .* data \| docker run`)
	simMigQuietRe   = regexp.MustCompile(`^(IFS= read -r k; |(?:\{ )?sed -i '/ hostower-(?:migrate|backup-copy)-|\[ "\$\(ssh -F /dev/null |rm -rf ~/\.hostower/(?:migrate|backup-copy)/)`)
	simMigConfigRe  = regexp.MustCompile(`printf '%s\\n' '((?:[^']|'\\'')*)' > config\.json && `)
	simMigPrepareRe = regexp.MustCompile(`mkdir ~/\.hostower/apps/([a-z0-9-]+) && cd `)
)

// simHostKey 是一台模拟主机的 SSH 主机公钥（按地址算出来的，所以别的主机扫到的和它自己读到的一样）。
func simHostKey(addr string) string {
	sum := sha256.Sum256([]byte("hostkey " + addr))
	return "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI" + base64.RawStdEncoding.EncodeToString(sum[:])
}

func simImageID(image string) string {
	sum := sha256.Sum256([]byte("image " + image))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (s *Sim) migrateCommand(h inventory.Host, sh *simHost, cmd string) (lines []string, code int, ok bool) {
	apps := sh.appMap()
	switch {
	case simMigSrcRe.MatchString(cmd):
		// 旧主机上的检查：compose、容器用的镜像、挂载清单、数据的大小。
		inst := simMigSrcRe.FindStringSubmatch(cmd)[1]
		a := apps[inst]
		if a == nil {
			return []string{"== compose", "cat: compose.yaml: No such file or directory", "== end"}, 0, true
		}
		lines = append(append([]string{"== compose"}, a.composeText()...), "", "== images")
		for _, img := range a.images {
			lines = append(lines, img+" "+simImageID(img))
		}
		lines = append(lines, "== mounts")
		for i, svc := range a.services {
			c := "/" + a.containerName(inst, svc)
			if i == 0 && !a.noData {
				lines = append(lines, c+"|volume|"+inst+"_data|/var/lib/docker/volumes/"+inst+"_data/_data|/data",
					c+"|bind||/home/deploy/.hostower/apps/"+inst+"/config|/config")
				// 有的实例还挂了一个主机目录、在挂载之外写了点东西：演示“不会迁移”的提醒。
				if sh.seed > 0.4 {
					lines = append(lines, c+"|bind||/srv/"+inst+"|/files")
				}
			}
			lines = append(lines, c+"|bind||/etc/localtime|/etc/localtime")
		}
		lines = append(lines, "== diff", "C /run", "A /run/app.pid")
		if sh.seed > 0.4 {
			lines = append(lines, "C /opt", "A /opt/plugins", "A /opt/plugins/custom.so")
		}
		lines = append(lines, "== digests")
		for _, img := range a.images {
			repo := img
			if i := strings.LastIndex(img, ":"); i > 0 {
				repo = img[:i]
			}
			lines = append(lines, simImageID(img)+" "+repo+"@"+simImageID("digest "+img))
		}
		if a.noData {
			lines = append(lines, "== home", "/home/deploy", "== sizes", "== entries", "app.json", "compose.yaml", "== du")
		} else {
			lines = append(lines, "== home", "/home/deploy", "== sizes", inst+"_data 1.3GB", "== entries", ".env", "app.json", "compose.yaml", "config",
				"== du", "4.0K	/home/deploy/.hostower/apps/"+inst+"/app.json", "36K	/home/deploy/.hostower/apps/"+inst+"/config")
		}
		if strings.Contains(cmd, "echo '== files'") {
			return append(lines, a.backupSections(sh, inst)...), 0, true
		}
		return append(lines, "== arch", "x86_64", "== user", "deploy", "== hostkey", simHostKey(h.Addr)+" root@"+h.Name, "== ip", "ip="+h.Addr, "== end"), 0, true

	case simMigDstRe.MatchString(cmd):
		inst := simMigDstRe.FindStringSubmatch(cmd)[1]
		lines = []string{"== docker"}
		if h.HasTag("docker") {
			lines = append(lines, "docker", "compose")
		}
		lines = append(lines, "ssh", "== arch", "x86_64", "== exists")
		if apps[inst] != nil {
			lines = append(lines, "yes")
		}
		free := int64(float64(sh.diskKB) * (1 - sh.diskUse))
		lines = append(lines, "== volumes", "== free", "/dev/vda1 "+itoa(int(sh.diskKB))+" "+itoa(int(sh.diskKB-free))+" "+itoa(int(free))+" 40% /", "== ip", "ip="+h.Addr, "== mounts")
		for _, m := range simMountRe.FindAllStringSubmatch(cmd, -1) {
			if sh.hasCopy(m[1]) {
				lines = append(lines, "has "+m[1])
			}
		}
		lines = append(lines, "== keyscan")
		if m := simMigScanRe.FindStringSubmatch(cmd); m != nil {
			lines = append(lines, m[1]+" "+simHostKey(m[1]))
		}
		return append(lines, "== end"), 0, true

	case simMigUndoRe.MatchString(cmd):
		inst := simMigUndoRe.FindStringSubmatch(cmd)[1]
		if a := apps[inst]; a != nil && a.migrating {
			delete(apps, inst)
			return []string{" ✔ Container " + inst + "  Removed", " ✔ Volume " + inst + "_data  Removed", " ✔ Network " + inst + "_default  Removed"}, 0, true
		}
		return nil, 0, true

	case simMigKeygenRe.MatchString(cmd):
		sum := sha256.Sum256([]byte("migrate " + h.Name + cmd))
		return []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI" + base64.RawStdEncoding.EncodeToString(sum[:]) + " " + simMigKeygenRe.FindStringSubmatch(cmd)[1]}, 0, true

	case simMigPullRe.MatchString(cmd):
		sum := sha256.Sum256([]byte(cmd))
		return []string{"Unable to find image 'busybox:1.37' locally", "1.37: Pulling from library/busybox", "Status: Downloaded newer image for busybox:1.37",
			"hostower: 数据已核对一致 " + hex.EncodeToString(sum[:]) + "  -"}, 0, true

	case simMigUpRe.MatchString(cmd):
		inst := simMigUpRe.FindStringSubmatch(cmd)[1]
		a := apps[inst]
		if a == nil {
			return []string{"bash: cd: ~/.hostower/apps/" + inst + ": No such file or directory"}, 1, true
		}
		a.stopped = false
		for _, svc := range a.services {
			lines = append(lines, " ✔ Container "+inst+"-"+svc+"-1  Healthy              4.2s")
		}
		return lines, 0, true

	case simMigMarkRe.MatchString(cmd):
		// 改写旧主机上的记录（标记已迁出，或回滚时改回去）。
		m := simMigMarkRe.FindStringSubmatch(cmd)
		if a := apps[m[1]]; a != nil {
			a.record = m[2]
		}
		return nil, 0, true

	case simMigCleanRe.MatchString(cmd):
		if a := apps[simMigCleanRe.FindStringSubmatch(cmd)[1]]; a != nil {
			a.migrating = false
		}
		return nil, 0, true

	case simMigQuietRe.MatchString(cmd):
		return nil, 0, true
	}
	return nil, 0, false
}
