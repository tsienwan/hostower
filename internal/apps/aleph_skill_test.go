package apps

import (
	"strings"
	"testing"
)

// 从真正随插件分发的模板生成测试版本。以后发布新技能无需修改旧版升级场景。
const skillVersions = `
template=RESOURCE_SKILL
release_header="version: "+_skill_version(template.encode())
assert release_header!="version: " and template.count(release_header)==1
def test_skill(version):
    return template.replace(release_header,"version: "+version,1)
RESOURCE_SKILL=test_skill("1.0.0")
`

func TestAlephSearchCardSkillUpgrade(t *testing.T) {
	runAlephConfig(t, skillVersions+`
home=Path.cwd()
sync_skill(home,True)
assert skill_info(home)["skill_version"]=="1.0.0"
RESOURCE_SKILL=template
latest=_skill_version(template.encode())
assert skill_info(home)==dict(state="update",skill_latest=latest,skill_version="1.0.0")
sync_skill(home,True)
assert skill_info(home)==dict(state="installed",skill_latest=latest,skill_version=latest)
`)
}

func TestAlephManagedSkill(t *testing.T) {
	if !strings.Contains(alephResourceSkill, "name: aleph-resources") || strings.Contains(alephResourcesPy, "__ALEPH_RESOURCE_SKILL__") {
		t.Fatal("资源技能没有打包进插件")
	}
	runAlephConfig(t, skillVersions+`
import secrets, types, shutil
base = Path.cwd()
home = base/"profiles"/"writer"
home.mkdir(parents=True)
path = home/"skills"/"aleph-resources"/"SKILL.md"
url = "https://example.com/agent-resources"
key = "aleph_res_"+secrets.token_urlsafe(32)
grant = secrets.token_hex(8)
inspect_grant = lambda u,k,m: dict(version=1, url=url, mode=m, grant=grant, limit=2)
refresh = []
(home/"state.db").touch()
def fake_store(scope):
    sessions = types.SimpleNamespace(request_prompt_refresh=lambda s:refresh.append((scope.profile_dir,s)))
    return contextlib.nullcontext(types.SimpleNamespace(sessions=sessions))
sys.modules["persistence_assembly"]=types.SimpleNamespace(open_persistence=fake_store,
    profile_scope=lambda home:types.SimpleNamespace(profile_dir=home))
def connect():
    sys.stdin=io.StringIO(key)
    apply_change(home,"connect","confirm",url)
def commit():
    if os.name == "posix":
        # 走面板在容器内的入口。刷新提示词不能再启动 Hermes 争用同一把锁。
        sys.argv=["script","commit","writer","confirm",url]
        main()
    else:
        apply_change(home,"commit","","")
connect()
assert not path.exists()
apply_change(home,"rollback","","")
commit()
assert not path.exists() and not refresh
connect()
if os.name == "posix":
    with lock(base):
        try:
            commit()
        except BlockingIOError:
            pass
        else:
            raise AssertionError("没有拒绝并发写入")
    assert not path.exists() and not refresh
commit()
assert path.read_bytes()==RESOURCE_SKILL.encode() and "save_resource" in RESOURCE_SKILL
assert key not in RESOURCE_SKILL and url not in RESOURCE_SKILL and grant not in RESOURCE_SKILL
assert refresh==[(home,None)] and not (base/"skills").exists()
sync_skill(home,True)
assert len(refresh)==1
# 模拟新版本更新已接入的助手。试连旧版授权时也只更新技能，不动密钥和配置。
saved = snapshot(home)
RESOURCE_SKILL = test_skill("1.0.1") + "新版本"
profile = "writer"
subprocess.run = lambda *a,**k: types.SimpleNamespace(returncode=0)
apply_change(home,"check","","")
assert path.read_bytes()==RESOURCE_SKILL.encode() and snapshot(home)==saved and len(refresh)==2
# 换了同名助手目录时，不能据旧记录改动另一份技能。
other = base/"profiles"/"reader"
shutil.copytree(home/"skills",other/"skills")
copy = other/"skills"/"aleph-resources"/"SKILL.md"
sync_skill(other,False)
assert copy.read_bytes()==RESOURCE_SKILL.encode()
apply_change(home,"disconnect","","")
assert path.exists()
apply_change(home,"rollback","","")
commit()
assert path.exists() and len(refresh)==2
(path.parent/"NOTES.md").write_text("keep")
apply_change(home,"disconnect","","")
commit()
assert not path.exists() and (path.parent/"NOTES.md").read_text()=="keep"
assert copy.exists() and len(refresh)==3
assert resource_skill(home)=="available"
connect()
commit()
assert path.read_bytes()==RESOURCE_SKILL.encode() and (path.parent/"NOTES.md").read_text()=="keep"
assert len(refresh)==4
`)
}

func TestAlephSkillInitialInstallRecovery(t *testing.T) {
	runAlephConfig(t, `
home = Path.cwd()
folder = home/"skills"/"aleph-resources"
path,stamp = folder/"SKILL.md",folder/".hostower-skill.json"
sync_skill(home,False)
assert not folder.exists()
folder.mkdir(parents=True)
for action in ("connect", "disconnect", "remove", "install"):
    try:
        resource_skill(home,action)
    except Refused:
        pass
    else:
        raise AssertionError("接管了用户的空目录")
    assert folder.is_dir() and not list(folder.iterdir())
folder.rmdir()
original=write
def interrupt(p,v,**kwargs):
    if p.name==fail_at:
        raise OSError("interrupted")
    original(p,v,**kwargs)
write=interrupt
fail_at=stamp.name
sync_skill(home,True)
assert resource_skill(home)=="available" and not folder.exists()
fail_at=path.name
sync_skill(home,True)
assert resource_skill(home)=="available" and not path.exists() and marker(stamp)["policy"]=="auto"
write=original
sync_skill(home,True)
assert resource_skill(home)=="installed" and path.read_bytes()==RESOURCE_SKILL.encode()
# 自动移除后留下的记录不再认领同名用户文件。
sync_skill(home,False)
assert resource_skill(home)=="available" and not path.exists() and marker(stamp)["digest"] is None
path.write_bytes(b"owned")
sync_skill(home,True)
sync_skill(home,False)
assert path.read_bytes()==b"owned"
`)
}

func TestAlephManagedVersionConflictRemoval(t *testing.T) {
	runAlephConfig(t, skillVersions+`
for policy in ("manual","auto"):
    for latest in ("1.0.0","1.1.0"):
        home=Path.cwd()/(policy+latest)
        home.mkdir()
        folder=home/"skills"/"aleph-resources"
        path,stamp=folder/"SKILL.md",folder/".hostower-skill.json"
        RESOURCE_SKILL=test_skill("1.1.0")
        resource_skill(home, "install" if policy=="manual" else "connect")
        original=path.read_bytes()
        RESOURCE_SKILL=test_skill(latest)+"\n另一份内容"
        assert skill_info(home)==dict(state="conflict",skill_latest=latest,skill_version="1.1.0")
        pins=dict(expected=latest,installed="1.1.0")
        def reject(action,**kwargs):
            before=path.read_bytes(),stamp.read_bytes()
            try:
                skill_info(home,action,**kwargs)
            except Refused:
                pass
            else:
                raise AssertionError("冲突时错误地改写了文件")
            assert before==(path.read_bytes(),stamp.read_bytes())
        reject("install",**pins)
        reject("remove")
        reject("remove",expected="2.0.0",installed="1.1.0")
        reject("remove",expected=latest,installed="1.0.0")
        path.write_bytes(original+b"custom")
        reject("remove",**pins)
        reject("disconnect")
        path.write_bytes(original)
        sync_skill(home,True)
        assert path.read_bytes()==original
        sync_skill(home,False)
        if policy=="manual":
            assert path.read_bytes()==original
            assert skill_info(home,"remove",**pins)==dict(state="disabled",skill_latest=latest)
            sync_skill(home,True)
            assert marker(stamp)["policy"]=="disabled"
        else:
            assert resource_skill(home)=="available" and marker(stamp)["policy"]=="auto"
        assert not path.exists()
`)
}

func TestAlephSkillProtectsUserFiles(t *testing.T) {
	runAlephConfig(t, `
home = Path.cwd()
folder = home/"skills"/"aleph-resources"
path = folder/"SKILL.md"
stamp = folder/".hostower-skill.json"
folder.mkdir(parents=True)
path.write_text("personal")
sync_skill(home,True)
sync_skill(home,False)
assert path.read_text()=="personal" and not stamp.exists()
path.unlink()
folder.rmdir()
sync_skill(home,True)
assert path.exists()
# 模拟读取模板时用户写回修改后的技能。
original = _skill_template
def edit_during_read():
    path.write_text("edited")
    return original()
_skill_template = edit_during_read
before = stamp.read_bytes()
sync_skill(home, False)
assert path.read_text()=="edited" and stamp.read_bytes()==before
_skill_template = original
sync_skill(home,True)
sync_skill(home,False)
assert path.read_text()=="edited"
if os.name == "posix":
    # 目录、说明、安装记录均不能透过链接读写，硬链接和特殊文件也不能被覆盖。
    path.unlink()
    saved=stamp.read_bytes()
    stamp.unlink()
    outside=home/"outside"
    outside.mkdir()
    content=outside/"SKILL.md"
    content.write_bytes(RESOURCE_SKILL.encode())
    rogue=outside/stamp.name
    rogue.write_bytes(saved)
    for target in (folder.parent,folder,path,stamp):
        if target==folder.parent:
            folder.rmdir()
            folder.parent.rmdir()
            target.symlink_to(outside)
        elif target==folder:
            folder.rmdir()
            target.symlink_to(outside)
        elif target==path:
            stamp.write_bytes(saved)
            target.symlink_to(content)
        else:
            path.write_bytes(RESOURCE_SKILL.encode())
            target.symlink_to(rogue)
        sync_skill(home,True)
        sync_skill(home,False)
        assert target.is_symlink() and content.read_bytes()==RESOURCE_SKILL.encode() and rogue.read_bytes()==saved
        assert not (outside/folder.name).exists()
        target.unlink()
        folder.mkdir(parents=True,exist_ok=True)
        path.unlink(missing_ok=True)
        stamp.unlink(missing_ok=True)
    stamp.write_bytes(saved)
    os.link(content,path)
    sync_skill(home,False)
    assert path.exists()
    path.unlink()
    os.mkfifo(path)
    sync_skill(home,True)
    assert path.is_fifo()
`)
}

func TestAlephStandaloneSkill(t *testing.T) {
	runAlephConfig(t, skillVersions+`
home = Path.cwd()
root = home/"plugins"/"aleph-link"
__file__ = str(root/"aleph_resources.py")
source = root/"aleph-resources"/"SKILL.md"
source.parent.mkdir(parents=True)
source.write_bytes(RESOURCE_SKILL.encode())
RESOURCE_SKILL = "__ALEPH_RESOURCE_SKILL__"
assert resource_skill(home)=="available"
assert resource_skill(home,"install")=="installed"
target = home/"skills"/"aleph-resources"/"SKILL.md"
assert target.read_bytes()==source.read_bytes()
source.write_bytes(test_skill("1.1.0").encode()+b"\nNew edition")
assert resource_skill(home)=="update"
assert resource_skill(home,"install")=="installed" and target.read_bytes()==source.read_bytes()
assert resource_skill(home,"remove")=="disabled" and not target.exists() and source.is_file()
`)
}

func TestAlephSkillVersioning(t *testing.T) {
	runAlephConfig(t, skillVersions+`
home=Path.cwd()
folder=home/"skills"/"aleph-resources"
path,stamp=folder/"SKILL.md",folder/".hostower-skill.json"
def release(version):
    global RESOURCE_SKILL
    RESOURCE_SKILL=test_skill(version)
def apply(action, expected, installed):
    return skill_info(home, action, expected=expected, installed=installed)
def reject(action, expected, installed):
    before=(path.read_bytes(),stamp.read_bytes())
    try:
        apply(action,expected,installed)
    except Refused:
        pass
    else:
        raise AssertionError("不能写入陈旧版本")
    assert before==(path.read_bytes(),stamp.read_bytes())
assert skill_info(home)==dict(state="available",skill_latest="1.0.0")
assert apply("install","1.0.0","")==dict(state="installed",skill_version="1.0.0",skill_latest="1.0.0")
saved=marker(stamp)
assert saved["version"]==1 and saved["skill_version"]=="1.0.0" and saved["policy"]=="manual"
# 未标版的旧记录可按已验证内容识别，列表读取不写盘。不同的无版本旧内容只允许明确升级。
del saved["skill_version"]
stamp.write_bytes(json.dumps(saved).encode())
assert skill_info(home)["skill_version"]=="1.0.0" and "skill_version" not in marker(stamp)
old=template.replace(release_header+"\n","",1).encode()
path.write_bytes(old)
saved["digest"]=hashlib.sha256(old).hexdigest()
stamp.write_bytes(json.dumps(saved).encode())
assert skill_info(home)==dict(state="update",skill_latest="1.0.0")
sync_skill(home,True)
assert path.read_bytes()==old
reject("install","1.0.0","0.0.1")
assert apply("install","1.0.0","")["skill_version"]=="1.0.0"
# 手工安装的技能不随重启和授权变更更新、移除。版本按数字比较，升级时核对两端版本。
release("1.9.0")
sync_skill(home,True)
sync_skill(home,False)
assert skill_info(home)==dict(state="update",skill_latest="1.9.0",skill_version="1.0.0")
release("1.10.0")
reject("install","1.9.0","1.0.0")
assert apply("install","1.10.0","1.0.0")["skill_version"]=="1.10.0"
assert marker(stamp)["policy"]=="manual"
reject("remove","1.10.0","1.0.0")
release("1.9.0")
assert skill_info(home)==dict(state="conflict",skill_latest="1.9.0",skill_version="1.10.0")
reject("install","1.9.0","1.10.0")
release("1.10.0")
RESOURCE_SKILL+="\n同版本另一份内容"
assert skill_info(home)["state"]=="conflict"
reject("install","1.10.0","1.10.0")
release("1.10.0")
assert apply("remove","1.10.0","1.10.0")==dict(state="disabled",skill_latest="1.10.0")
release("2.0.0")
sync_skill(home,True)
assert skill_info(home)==dict(state="disabled",skill_latest="2.0.0")
assert not path.exists() and marker(stamp)["policy"]=="disabled"
assert apply("install","2.0.0","")["skill_version"]=="2.0.0"
`)
}

func TestAlephAutoSkillUpgradeRecovery(t *testing.T) {
	runAlephConfig(t, skillVersions+`
home=Path.cwd()
folder=home/"skills"/"aleph-resources"
path,stamp=folder/"SKILL.md",folder/".hostower-skill.json"
initial=RESOURCE_SKILL
sync_skill(home,True)
assert marker(stamp)["policy"]=="auto"
RESOURCE_SKILL=test_skill("1.1.0")
# 安装记录写完而技能文件还没更新时中断，仍对外报告磁盘上的实际版本。
real_write=write
def interrupted(p, v, **options):
    if p==path:
        raise OSError()
    real_write(p,v,**options)
write=interrupted
sync_skill(home,True)
write=real_write
assert marker(stamp)["previous_version"]=="1.0.0"
assert skill_info(home)==dict(state="update",skill_latest="1.1.0",skill_version="1.0.0")
sync_skill(home,True)
assert skill_info(home)["skill_version"]=="1.1.0" and "previous_version" not in marker(stamp)
saved=(path.read_bytes(),stamp.read_bytes())
RESOURCE_SKILL=initial
sync_skill(home,True)
assert skill_info(home)["state"]=="conflict" and saved==(path.read_bytes(),stamp.read_bytes())
RESOURCE_SKILL=test_skill("1.1.0")+"\nconflict"
sync_skill(home,True)
assert skill_info(home)["state"]=="conflict" and saved==(path.read_bytes(),stamp.read_bytes())
RESOURCE_SKILL=test_skill("1.1.1")
assert skill_info(home,"install",expected="1.1.1",installed="1.1.0")["state"]=="installed"
assert marker(stamp)["policy"]=="auto"
RESOURCE_SKILL=test_skill("1.2.0")
sync_skill(home,True)
assert skill_info(home)["skill_version"]=="1.2.0"
sync_skill(home,False)
assert skill_info(home)==dict(state="available",skill_latest="1.2.0")
sync_skill(home,True)
assert resource_skill(home,"remove")=="disabled"
sync_skill(home,False)
sync_skill(home,True)
assert not path.exists() and marker(stamp)["policy"]=="disabled"
assert resource_skill(home,"install")=="installed"
sync_skill(home,False)
assert path.exists() and marker(stamp)["policy"]=="manual"
`)
}
