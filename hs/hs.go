/*
seps( CmdHistory :357 pout( :271 SshCancel :778
User USER userkey bufio.Writer TrimSuffix logstatus
host [ :pb "<" :549 perrstatus(
*/
/*
HISTORY
020/0605	v1
020/1016	repl
020/302	2020/10/28 stdin reading support
020/302	interrupt signal (ctrl+c) catching so only child processes get it
	still not working with root sessions:
	Oct 28 21:37:28 ci sshd[3685911]: error: session_signal_req: session signalling requires privilege separation
020/357	UserKeyFile support
021/0502	InReaderBufferSize
021/1117	SILENT
023/0827	VERBOSE
023/0827	keepalive
025/0108	sighup
025/0823	Status TermInverse
026/04	cmd<TAB> and cmd arg<TAB> "autocompletion"
026/0601	clip[]
026/0816	save cmd history to $HOME/config/hs/$DATE-$HOST
026/0821	interrupt signal
*/
/*
GoGet
GoBuildNull
GoBuild
GoRun -- put a '<' <readme.text #ae:>>
Kill GoRun
*/
/*
VARIABLES
`host` variable is checked before every command execution: if it is empty then run locally; otherwise run via ssh.
`user` variable stores user name if run via ssh.
'pass'
'keyfile'
'key'
`status` variable tells exit status of the last command executed.

//
notes for possible future scripting language:
Reserved words:
ls, ll [path] / list directory of file by path
cd [dir] / change $dir
if X { one } else { two } / branch execution
for x, y := / loop
! / negate $status
~ regexp string / match string against regexp
exit [status] / exit shell with status
//

TABS separate arguments

comments start with < or >
< example
> another example
<
< one more
>
we will see

file redirection must be very short for stdin, stdout, stderr
file redir and piping to fork-exec  must not overlap
NO automatic globbing
EXPLICIT env var expansion env[var name] ? 
	
what do i use ! (sh) in ae for?
- filtering output - piping to grep or g - 
	filtering must be part of lang
- piping processes - 
	
- file redirections
	shorter form for >/dev/null and </dev/null
	
- "~" - check home dir - 
	there should be no "~" for home dir. "." should always be home dir. and all paths are relative to home dir unless it is an absolute path. 
- globbing - 
	instead of globbing - find-like lang ( (type=d name*=abc*)+(type=f name~=.*)-(type=f name=.DS_Store) )
- cycles - for f in glob - 
- setting env vars - 
	local vars and env vars must be different. local vars are typed. env vars is a map[string]string.


*/
package main
import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/ioutil"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	ssh "golang.org/x/crypto/ssh"
	proxy "golang.org/x/net/proxy"
	//unix "golang.org/x/sys/unix"
)
const (
	N   = ""
	SP  = " "
	TAB = "\t"
	NL  = "\n"
	CR  = "\r"
	SEP = ","
	
	PortDefault = "22"
	SshKeepAliveInterval time.Duration = 11 * time.Second
	InReaderBufferSize = 100 * 1000
)

type CmdHistoryRecord struct {
	Timestamp time.Time
	Cmds      string
}
var (
	VERSION string
	DEBUG bool
	VERBOSE bool
	UID, GID int
	CURDIR  string
	PATH string
	TERM string
	
	PROXY string // proxy chain separated by semicolons
	ProxyChain = []string{}
	ProxyDialer proxy.Dialer
	ProxyConn net.Conn
	
	HostAddr string // host network address to run commands on: set empty to run with exec() and hostname[:port] to use ssh transport
	
	SshGatherHostInfo bool
	HostName string
	HostBootTime int64
	HostBootId string
	HostKernelName  string
	HostKernelRelease string
	HostArch string
	
	AllPathCmds []string
	AllFiles []string
	
	SshClientConfig *ssh.ClientConfig
	SshConn *ssh.Conn
	SshClient *ssh.Client
	SshCtx context.Context
	SshErr error
	SshCtxCancelDef func() = func(){ perr("DEBUG ssh no session to cancel") }
	SshCtxCancel func() = SshCtxCancelDef
	
	USER string // user name
	
	UserPass string
	UserKeyFile string
	UserKey string
	UserSigner ssh.Signer
	UserAuthMethod ssh.AuthMethod
	
	Status string // status of the last run command
	
	CmdHistoryMax = 1111
	CmdHistoryDir = "$HOME/config/hs"
	CmdHistory []CmdHistoryRecord
	CmdHistoryPath string
	
	ClipEnabled bool
	
	args = os.Args[1:]
	F = fmt.Sprintf
	EF = fmt.Errorf
	pout = fmt.Print
	exit = os.Exit
)

func init() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		pout(VERSION+NL)
		exit(0)
	}
	UID = os.Getuid()
	GID = os.Getgid()
	if os.Getenv("DEBUG")!="" { DEBUG = true }
	if os.Getenv("VERBOSE")!="" { VERBOSE = true }
	if v := os.Getenv("TERM"); v!="" { TERM = v }
	PATH = os.Getenv("PATH")
	perr(F("DEBUG PATH [%s]", AtonString(PATH)))
	var err error
	
	PROXY = os.Getenv("proxy")
	perr(F("VERBOSE PROXY [%s]", PROXY))
	ProxyChain = strings.FieldsFunc(PROXY, func(c rune) bool { return c == ';' })
	perr(F("VERBOSE ProxyChain <%d> %v", len(ProxyChain), ProxyChain))
	ProxyDialer = proxy.Direct
	
	if os.Getenv("home")=="" {
		err = os.Setenv("home", os.Getenv("HOME"))
		if err!=nil { perr(F("WARNING Setenv [home] %v", err)) }
	}
	
	HostAddr = os.Getenv("host")
	perr(F("VERBOSE HostAddr [%s]", HostAddr))
	if HostAddr=="" {
		perr("WARNING host env var empty so running commands locally")
	}
	
	USER = os.Getenv("user")
	perr(F("VERBOSE USER [%s]", USER))
	if USER=="" {
		USER = os.Getenv("USER")
		perr(F("VERBOSE USER [%s]", USER))
		err = os.Setenv("user", USER)
		if err!=nil { perr(F("ERROR Setenv [user] %v", err)) ; exit(1) }
	}
	if USER=="" {
		if HostAddr!="" { perr("ERROR user env var empty") ; exit(1) }
		perr(F("WARNING user env var empty so running commands as current user uid<%d> gid<%d>", UID, GID))
	}
	
	UserPass = os.Getenv("pass")
	if UserPass!="" {
		UserAuthMethod = ssh.Password(UserPass)
	}
	perr(F("DEBUG UserPass [%s]", AtonString(UserPass)))
	
	UserKeyFile = os.ExpandEnv(os.Getenv("keyfile"))
	if UserKeyFile!="" {
		userkeybb, err := ioutil.ReadFile(UserKeyFile)
		if err!=nil { perr(F("ERROR Read UserKeyFile [%s] %v", UserKeyFile, err)) ; exit(1) }
		UserKey = string(userkeybb)
	}
	
	if v := os.Getenv("key"); v!="" { UserKey = v }
	if UserKey!="" {
		UserSigner, err = ssh.ParsePrivateKey([]byte(UserKey))
		if err!=nil { perr(F("ERROR ParsePrivateKey %v", err)) ; exit(1) }
		UserAuthMethod = ssh.PublicKeys(UserSigner)
	}
	perr(F("VERBOSE UserKey [%s]", UserKey))
	
	if HostAddr!="" && UserAuthMethod==nil { perr("ERROR no user auth method provided; no pass, no key, no keyfile") ; exit(1) }
	
	SshClientConfig = &ssh.ClientConfig{
		User: USER,
		Auth: []ssh.AuthMethod{UserAuthMethod},
		Timeout: 11 * time.Second,
		//ClientVersion: "hs", // NewClientConn: ssh: handshake failed: ssh: invalid packet length, packet too large
		//HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			perr(F("VERBOSE ssh server public key type[%s] hex[%s]", key.Type(), hex.EncodeToString(key.Marshal())))
			return nil
		},
		BannerCallback: func(msg string) error {
			msg = strings.TrimSpace(msg)
			sep := N
			if strings.Contains(msg, NL) { sep = NL }
			perr(F("ssh server banner [%s%s]", sep, msg))
			return nil
		},
	}
}

func main() {
	var err error
	
	sigchan := make(chan os.Signal, 1)
	signal.Notify(sigchan, syscall.SIGINT, syscall.SIGHUP, syscall.SIGTERM)
	go func() {
		for {
			sig := <-sigchan
			switch sig {
			case syscall.SIGINT:
				fmt.Fprint(os.Stderr, NL)
				perr("interrupt signal")
				SshCtxCancel()
			case syscall.SIGHUP:
				fmt.Fprint(os.Stderr, NL)
				perr("hangup signal")
				exit(2)
			case syscall.SIGTERM:
				fmt.Fprint(os.Stderr, NL)
				perr("termination signal")
				exit(0)
			}
		}
	}()
	
	if len(args)>0 {
		if args[0] == "--" {
			args = args[1:]
		} else {
			perr("ERROR the first argument should be '--' e.g. `hs -- id`")
			exit(1)
		}
	}
	
	if HostAddr=="" && len(args)>0 {
		perr("ERROR arguments not supported for local run")
		exit(1)
	}
	
	if HostAddr!="" && len(args)==0 {
		SshGatherHostInfo = true
	}
	
	if HostAddr=="" {
		
		HostName, err = os.Hostname()
		if err!=nil {
			perr(F("ERROR os.Hostname %v", err))
			exit(1)
		}
		//Hostname = strings.TrimSuffix(Hostname, ".local")
		//perr(F("Hostname [%s]", Hostname))
		
		u, err := user.Current()
		if err!=nil {
			perr(F("WARNING user.Current %v", err))
		}
		USER = u.Username
		
		/*
		boottimetv, err := unix.SysctlTimeval("kern.boottime")
		if err!=nil {
			perr(F("ERROR SysctlTimeval kern.boottime  %v", err))
			exit(1)
		}
		HostBootTime = boottimetv.Sec
		*/
		
	} else {
		
		if len(ProxyChain) > 0 {
			for _, p := range ProxyChain {
				proxyurl, err := url.Parse(p)
				if err!=nil {
					perr(F("ERROR proxy url [%s]` %v", p, err))
					exit(1)
				}
				pd, err := proxy.FromURL(proxyurl, ProxyDialer)
				if err!=nil {
					perr(F("ERROR proxy from url [%s] %v", p, err))
					exit(1)
				}
				ProxyDialer = pd
			}
		}
		
		var addrerr *net.AddrError
		if _, _, err := net.SplitHostPort(HostAddr); err!=nil {
			if errors.As(err, &addrerr) && addrerr.Err == "missing port in address" {
				if len(HostAddr) > 2 && HostAddr[0] == '[' && HostAddr[len(HostAddr)-1] == ']' && net.ParseIP(HostAddr[1:len(HostAddr)-1])!=nil {
					HostAddr = HostAddr[1 : len(HostAddr)-1]
				}
				if ip := net.ParseIP(HostAddr); ip!=nil {
					perr(F("DEBUG ip [%s]", ip.String()))
					HostAddr = net.JoinHostPort(ip.String(), PortDefault)
				} else {
					HostAddr = net.JoinHostPort(HostAddr, PortDefault)
				}
			} else {
				perr(F("ERROR SplitHostPort %v", err))
				exit(1)
			}
		}
		
		perr(F("DEBUG HostAddr [%s]", HostAddr))
		err = sshconnect()
		if err!=nil {
			perr(F("ERROR ssh connect %v", err))
		}
		if SshClient!=nil {
			defer SshClient.Close()
		}
	}
	
	CmdHistoryDir = os.ExpandEnv(CmdHistoryDir)
	err = os.MkdirAll(CmdHistoryDir, 0700)
	if err!=nil {
		perr(F("ERROR MkdirAll [%s] %v", AtonString(CmdHistoryDir), err))
		exit(1)
	}
	CmdHistoryPath = fmttime(time.Now())+HostName
	CmdHistoryPath = filepath.Join(CmdHistoryDir, CmdHistoryPath)
	perr(F("DEBUG CmdHistoryPath [%s]", AtonString(CmdHistoryPath)))
	CmdHistoryAppend(F(
		"host[%s] user[%s] uid<%d> gid<%d> curdir[%s] path[%s] term[%s]",
		AtonString(HostAddr), AtonString(USER), UID, GID, AtonString(CURDIR), AtonString(PATH), AtonString(TERM),
	))
	
	inreader := bufio.NewReaderSize(os.Stdin, InReaderBufferSize)
	
	readcmdstdin := false
	cmd := args[:]
	if len(cmd)>0 && cmd[len(cmd)-1] == "<" {
		readcmdstdin = true
		cmd = cmd[:len(cmd)-1]
	}
	cmds := strings.Join(cmd, TAB)
	if len(cmd)>0 {
		if readcmdstdin {
			perr(TermUnderline(F("host=%s user=%s hs --", HostAddr, USER) + TAB + cmds + TAB + TermInverse("stdin:")))
		}
		Status, err = run(cmds, cmd, inreader)
		if err!=nil {
			perr(TermUnderline(F("host=%s user=%s hs --", HostAddr, USER) + TAB + cmds + TAB + F("%s %v", TermInverse("ERROR"), err)))
			exit(1)
		}
		perr(TermUnderline(F("host=%s user=%s hs --", HostAddr, USER) + TAB + cmds + TAB + F("status[%s]", TermInverse(Status))))
		exit(0)
	}
	
	var stdinbb []byte
	
	for {
		
		if CURDIR=="" || HostAddr=="" {
			CURDIR, err = os.Getwd()
			if err!=nil {
				perr(TermInverse(F("ERROR os.Getwd %v", err)))
				exit(1)
			}
			if len(CURDIR)>0 && !strings.HasSuffix(CURDIR, string(filepath.Separator)) {
				CURDIR += string(filepath.Separator)
			}
		}
		
		perrstatus()
		
		cmds, err := inreader.ReadString('\n')
		if err!=nil {
			if err == io.EOF {
				perr("EOF")
				break
			}
			perr(F("ERROR ReadString %v", err))
			exit(1)
		}
		cmds = strings.TrimSuffix(cmds, NL)
		perr(F("DEBUG cmds [%s]", cmds))
		if cmds=="" { continue }
		
		switch cmds {
		
		case ":q":
			exit(0)
			
		case ":help":
			pout(
				":q"+TAB+"quit"+NL+
				":help"+TAB+"usage"+NL+
				":t"+TAB+"current time"+NL+
				":p"+TAB+"commands history"+NL+
				":wd"+TAB+"working directory"+NL+
				":path"+TAB+"path"+NL+
				":pb"+TAB+"clipboard"+NL+
				":clip"+TAB+"switch clipboard showing in status line"+NL,
			)
			continue
			
		case ":t":
			tnow := time.Now()
			pout(fmttime(tnow)+NL)
			continue
			
		case ":p":
			tnow := time.Now()
			for _, ic := range CmdHistory {
				pout(F("<%s>"+TAB+"<%s>ago"+TAB+"%s", fmttime(ic.Timestamp), fmtdur(tnow.Sub(ic.Timestamp)), ic.Cmds)+NL)
			}
			continue
			
		case ":wd":
			pout(CURDIR+NL)
			continue
			
		case ":path":
			pout(PATH+NL)
			continue
			
		case ":pb":
			clip, err := ClipGet()
			if err!=nil {
				perr(F("ERROR %v", err))
			} else {
				pout("["+clip+"]"+NL)
			}
			continue
			
		case ":clip":
			ClipEnabled = !ClipEnabled
			perr(F("ClibEnabled <%t>", ClipEnabled))
			continue
			
		}
		
		if strings.HasSuffix(cmds, TAB) {
			if HostAddr!="" {
				perr(strings.ReplaceAll(cmds, TAB, `\t`))
				// https://pkg.go.dev/strings#TrimPrefix
				cmds = strings.TrimSuffix(cmds, TAB)
				cmdsff := strings.Split(cmds, TAB)
				if len(cmdsff) == 1 {
					cmd := cmdsff[0]
					if len(AllPathCmds)==0 {
						err := GetAllPathCmds()
						if err!=nil {
							//perr(F("ERROR AllPathCmdsGet %v", err))
						}
					}
					for _, c := range AllPathCmds {
						if strings.HasPrefix(c, cmd) || strings.HasPrefix(path.Base(c), cmd) {
							pout(c + NL)
						}
					}
				} else if len(cmdsff) > 1 {
					fpath := cmdsff[len(cmdsff)-1]
					fpathdir := path.Dir(fpath)
					if fpathdir == "." {
						fpathdir = CURDIR
					}
					if ! strings.HasSuffix(fpathdir, "/") { fpathdir += "/" }
					err := GetAllFiles(fpathdir)
					if err!=nil {
						//perr(F("ERROR AllFilesGet %v", err))
					}
					for _, f := range AllFiles {
						// path.Join is intentional because filepath.Join would produce wrong result on Windows connecting to Unix machine
						if strings.HasPrefix(f, fpath) || strings.HasPrefix(f, path.Join(CURDIR, fpath)) {
							pout(f + NL)
						}
					}
				}
				continue
			} else {
				perr("TODO show available commands from PATH")
				continue
			}
		}
		
		if HostAddr=="" && !strings.Contains(cmds, TAB) && strings.HasSuffix(cmds, string(filepath.Separator)) {
			if di, err := os.Stat(cmds); err==nil && di.IsDir() {
				err := os.Chdir(cmds)
				if err!=nil {
					perr(TermInverse(F("ERROR Chdir [%s] %v",AtonString(cmds), err)))
				}
				continue
			}
		}
		
		if len(cmds)>0 && cmds[len(cmds)-1] == '<' {
			readcmdstdin = true
			cmds = cmds[:len(cmds)-1]
			cmds = strings.TrimRight(cmds, SP+TAB)
		}
		cmd := strings.Split(cmds, TAB)
		
		stdinbb = nil
		if readcmdstdin {
			perr(F("host=%s user=%s hs -- %s", HostAddr, USER, cmds) + TAB + TermUnderline("stdin:"))
			stdinbb, err = ioutil.ReadAll(os.Stdin)
			readcmdstdin = false
			if err!=nil {
				perr(F("ERROR stdin read %v", err))
				exit(1)
			}
		}
		
		Status, err = run(cmds, cmd, bytes.NewBuffer(stdinbb))
		if err!=nil {
			perr(TermUnderline(F("host=%s user=%s hs --", HostAddr, USER) + TAB + cmds + TAB + F("%s %v", TermInverse("ERROR"), err)))
			continue
		} else {
			perr(TermUnderline(F("host=%s user=%s hs --", HostAddr, USER) + TAB + cmds + TAB + F("status[%s]", TermInverse(Status))))
		}
	}
}

func ClipGet() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		pbb, err := exec.Command("pbpaste").Output()
		if err!=nil {
			return "", EF("ERROR exec pbpaste %v", err)
		}
		return string(pbb), nil
	default:
		return "", EF("TODO clipboard support")
	}
}

func TermItalic(s string) string {
	if TERM=="" { return s }
	return "\033[3m" + s + "\033[23m" //ae:]]
}

func TermUnderline(s string) string {
	if TERM=="" { return s }
	return "\033[4m" + s + "\033[24m" //ae:]]
}

func TermInverse(s string) string {
	if TERM=="" { return s }
	return "\033[7m" + s + "\033[27m" //ae:]]
}

func TermUnderlineInverse(s string) string {
	if TERM=="" { return s }
	return "\033[4;7m" + s + "\033[24;27m" //ae:]]
}

func perrstatus() {
	fmt.Fprint(os.Stderr, NL)
	if ClipEnabled {
		clip, err := ClipGet()
		if err==nil {
			if len(clip) > 123 { clip = clip[:123] + "…" }
			clip = strings.ReplaceAll(clip, NL, `\n`)
			clip = strings.ReplaceAll(clip, CR, `\r`)
			clip = strings.ReplaceAll(clip, TAB, `\t`)
			perr(TermUnderline("clip["+clip+"]"))
		}
	}
	var st string
	//st = F("status[%s]", TermInverse(Status))
	var uptime string
	if HostBootTime>0 {
		uptimesecs := uint64(time.Now().Unix() - HostBootTime)
		uptime = fmtdursec(uptimesecs)
	}
	st += F(
		"hostname[%s] uptime<%s> kernel[%s] curdir[%s] host=%s user=%s hs",
		AtonString(HostName), uptime, AtonString(HostKernelRelease), CURDIR, HostAddr, USER,
	)
	st = TermUnderline(st)
	perr(st)
}

func copynotify(dst io.Writer, src io.Reader, notify chan error) {
	_, err := io.Copy(dst, src)
	if notify != nil {
		notify <- err //ae:>
	}
}

func sshconnect() (err error) {
	ProxyConn, err = ProxyDialer.Dial("tcp", HostAddr)
	if err!=nil { return err }
	SshConn, SshNewChannelCh, SshRequestCh, err := ssh.NewClientConn(ProxyConn, HostAddr, SshClientConfig)
	if err!=nil { return err }
	// https://pkg.go.dev/golang.org/x/crypto/ssh#NewClient
	SshClient = ssh.NewClient(SshConn, SshNewChannelCh, SshRequestCh)
	
	if ! SshGatherHostInfo { return nil }
	var session *ssh.Session
	var outbb []byte
	var outvv []string
	
	//const CmdHostInfo = `sysctl -n kernel.ostype kern.ostype kernel.osrelease kern.osrelease kernel.hostname kern.hostname  kernel.random.boot_id kern.bootuuid kern.boottime `
	
	const CmdHostInfo = `uname -s -r -n -m `
	perr(F("host=%s user=%s hs -- %s", HostAddr, USER, CmdHostInfo))
	// https://pkg.go.dev/golang.org/x/crypto/ssh#Client.NewSession
	session, err = SshClient.NewSession()
	if err!=nil { return err }
	outbb, err = session.Output(CmdHostInfo)
	if err!=nil { perr(F("WARNING ssh [%s] Output %v", CmdHostInfo, err)) }
	session.Close()
	outvv = strings.Split(strings.TrimSpace(string(outbb)), SP)
	if len(outvv) > 0 { HostKernelName = outvv[0] }
	if len(outvv) > 1 { HostName = outvv[1] }
	if len(outvv) > 2 { HostKernelRelease = outvv[2] }
	if len(outvv) > 3 { HostArch = outvv[3] }
	
	const CmdCurDir = `pwd `
	perr(F("host=%s user=%s hs -- %s", HostAddr, USER, CmdCurDir))
	session, err = SshClient.NewSession()
	if err!=nil { return err }
	outbb, err = session.Output(CmdCurDir)
	if err!=nil { perr(F("WARNING ssh [%s] Output %v", CmdCurDir, err)) }
	CURDIR = strings.TrimRight(string(outbb), NL)
	if len(CURDIR)>0 && CURDIR[len(CURDIR)-1]!=filepath.Separator {
		CURDIR += string(filepath.Separator)
	}
	session.Close()
	
	if strings.ToLower(HostKernelName) != "linux" { return nil }
	
	const CmdHostBootInfo = `cat /proc/sys/kernel/random/boot_id /proc/stat `
	perr(F("host=%s user=%s hs -- %s", HostAddr, USER, CmdHostBootInfo))
	// https://pkg.go.dev/golang.org/x/crypto/ssh#Client.NewSession
	session, err = SshClient.NewSession()
	if err!=nil { return err }
	outbb, err = session.Output(CmdHostBootInfo)
	if err!=nil { perr(F("WARNING ssh [%s] Output %v", CmdHostBootInfo, err)) }
	session.Close()
	outvv = strings.Split(strings.TrimSpace(string(outbb)), NL)
	if len(outvv) > 0 {
		HostBootId = outvv[0]
		if len(HostBootId) > 4 {
			HostBootId = HostBootId[:4]
		}
	}
	if len(outvv) > 1 {
		for _, l := range outvv[1:] {
			if ff := strings.Fields(l); len(ff) == 2 && ff[0] == "btime" {
				HostBootTime, err = strconv.ParseInt(ff[1], 10, 64)
				if err!=nil { perr(F("WARNING ssh btime ParseInt [%s] %v",ff[1],  err)) }
			}
		}
	}
	
	return nil
}

func GetAllPathCmds() error {
	const CmdAllPathCmds = `dd="" ; for d in ${PATH//:/ } ; do test -L "$d" && d=$(readlink -f "$d") ; test -d "$d" && dd="$dd $d" ; done ; ddd="" ; for d in $dd ; do for di in $ddd ; do test "$di" = "$d" && continue 2 ; done ; ddd="$ddd $d" ; done ; for d in $ddd ; do find "$d/" -maxdepth 1 -type f -executable -print -o -type l -exec sh -c 'test -x "{}"' \; -print | LC_ALL=C sort ; done ;`
	perr(F("host=%s user=%s hs -- %s", HostAddr, USER, CmdAllPathCmds))
	session, err := SshClient.NewSession()
	if err!=nil {
		perr(F("ERROR CmdAllPathCmds NewSession %v", err))
		return err
	}
	outbb, err := session.Output(CmdAllPathCmds)
	if err!=nil {
		perr(F("WARNING CmdAllPathCmds Output %v", err))
		perr(string(outbb))
		return err
	}
	AllPathCmds = strings.Split(string(outbb), NL)
	perr(F("DEBUG AllPathCmds <%d>", len(AllPathCmds)))
	session.Close()
	return nil
}

func GetAllFiles(fpathdir string) error {
	const CmdAllFiles    = `find "%s" -maxdepth 1 -print | LC_ALL=C sort`
	perr(F("host=%s user=%s hs -- %s", HostAddr, USER, F(CmdAllFiles, fpathdir)))
	session, err := SshClient.NewSession()
	if err!=nil {
		perr(F("ERROR CmdAllFiles NewSession %v", err))
		return err
	}
	outbb, err := session.Output(F(CmdAllFiles, fpathdir))
	if err!=nil {
		perr(F("WARNING CmdAllFiles Output %v", err))
		perr(string(outbb))
		return err
	}
	AllFiles = strings.Split(string(outbb), NL)
	perr(F("DEBUG AllFiles <%d>", len(AllFiles)))
	session.Close()
	return nil
}

// https://github.com/golang/go/issues/21478
// https://github.com/golang/go/issues/19338
// https://pkg.go.dev/golang.org/x/crypto/ssh
func sshkeepalive(cl *ssh.Client, conn net.Conn, ctx context.Context) (err error) { //ae:>
	perr("DEBUG ssh keepalive start")
	t := time.NewTicker(SshKeepAliveInterval)
	defer t.Stop()
	for {
		/*
			err = conn.SetDeadline(time.Now().Add(2 * SshKeepAliveInterval))
			if err!=nil {
				perr(F("WARNING ssh keepalive failed to set deadline %v", err))
				return EF("failed to set deadline %w", err)
			}
		*/
		select {
		case <-t.C: //ae:>
			_, _, err = cl.SendRequest("keepalive@github.com/shoce/abc/hs", true, nil)
			if err!=nil {
				perr(F("WARNING ssh keepalive failed to send request %v", err))
				//return EF("keepalive failed to send request %w", err)
			} else {
				perr("DEBUG ssh keepalive request sent and confirmed")
			}
		case <-ctx.Done(): //ae:>
			perr("DEBUG ssh keepalive done")
			return nil
		}
	}
}

func sshrun(cmds string, cmd []string, stdin io.Reader) (status string, err error) {
	SshErr = nil
	if SshClient==nil {
		err = sshconnect()
		if err!=nil { return "", err }
	}
	session, err := SshClient.NewSession()
	if err!=nil {
		perr(F("ERROR NewSession %v", err))
		perr("reconnecting...")
		err = sshconnect()
		if err!=nil { return "", err }
		session, err = SshClient.NewSession()
	}
	if err!=nil {
		perr(F("ERROR NewSession %v", err))
		return "", err
	}
	//defer session.Close()
	/*
		for _, s := range []string{"dir"} {
			v := os.Getenv(s)
			if v=="" { continue }
			if err := session.Setenv(s, v); err!=nil {
				//ae:<<
				// ( echo ; echo AcceptEnv Dir ) >>/etc/ssh/sshd_config && systemctl reload sshd
				perr(F("ERROR Session.Setenv [%s] %v", s, err))
				return "", err
			}
		}
	*/
	/*
		err = session.Setenv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/snap/bin")
		if err!=nil {
			//ae:<<
			// ( echo ; echo AcceptEnv PATH ) >>/etc/ssh/sshd_config && systemctl reload sshd
			perr(F("ERROR Session.Setenv [PATH] %v", err))
			return "", err
		}
	*/
	if stdin!=nil {
		stdinpipe, err := session.StdinPipe()
		if err!=nil { return "", EF("ERROR session stdin pipe %v", err) }
		go func() {
			// https://pkg.go.dev/io#Copy
			_, err := io.Copy(stdinpipe, stdin)
			if err!=nil { perr(F("ERROR stdin pipe Copy %v", err)) }
			err = stdinpipe.Close()
			if err!=nil { perr(F("ERROR stdin pipe Close %v", err)) }
		}()
	}
	stdoutpipe, err := session.StdoutPipe()
	if err!=nil { return "", EF("stdout pipe for session %v", err) }
	stderrpipe, err := session.StderrPipe()
	if err!=nil { return "", EF("stderr pipe for session %v", err) }
	copyoutnotify := make(chan error)
	go copynotify(os.Stdout, stdoutpipe, copyoutnotify)
	copyerrnotify := make(chan error)
	go copynotify(os.Stderr, stderrpipe, copyerrnotify)
	
	defer func() { SshCtxCancel = SshCtxCancelDef }()
	SshCtx, SshCtxCancel = context.WithCancel(context.Background())
	err = session.Start(cmds)
	if err!=nil {
		perr(F("ERROR Start %v", err))
		return "", err
	}
	defer func(ctxcancel func()) { ctxcancel() }(SshCtxCancel)
	go sshkeepalive(SshClient, ProxyConn, SshCtx)
	go func(ctx context.Context) {
		<-ctx.Done() //ae:>
		var err error
		// https://pkg.go.dev/golang.org/x/crypto/ssh
		err = session.Signal(ssh.SIGINT)
		if err == io.EOF {
			//perr(F("WARNING session Signal [SIGINT] EOF"))
		} else if err!=nil {
			perr(F("WARNING session Signal [SIGINT] %v", err))
		} else {
			perr(F("DEBUG session Signal [SIGINT] ok"))
		}
		err = session.Close()
		if err == io.EOF {
			//perr(F("WARNING session Close EOF"))
		} else if err!=nil {
			perr(F("WARNING session Close %v", err))
		} else {
			perr(F("DEBUG session Close ok"))
		}
		return
	}(SshCtx)
	go func() {
		SshErr = session.Wait()
		SshCtxCancel()
		err = <-copyoutnotify
		if err != nil { perr(F("(%s) ERROR out copy %v", cmds, err)) }
		err = <-copyerrnotify
		if err != nil { perr(F("(%s) ERROR err copy %v", cmds, err)) }
	}()
	<-SshCtx.Done()
	if SshErr!=nil {
		switch SshErr.(type) {
		case *ssh.ExitMissingError:
			status = "missing"
		case *ssh.ExitError:
			exiterr := SshErr.(*ssh.ExitError)
			status = F("%d", exiterr.ExitStatus())
			if sig := exiterr.Signal(); sig != "" {
				status += "-" + sig
			}
		default:
			perr(F("ERROR Wait %v", SshErr))
		}
	}
	return status, nil
}

func localrun(cmds string, cmd []string, stdin io.Reader) (status string, err error) {
	if len(cmd)==0 { return "", EF("cmd empty") }
	var cmdargs []string
	if len(cmd) > 1 { cmdargs = cmd[1:] }
	command := exec.Command(cmd[0], cmdargs...)
	var stdinpipe io.WriteCloser
	var stdoutpipe, stderrpipe io.ReadCloser
	if stdin!=nil {
		stdinpipe, err = command.StdinPipe()
		if err!=nil { return "", EF("command stdin pipe %v", err) }
		go func() {
			_, err := io.Copy(stdinpipe, stdin)
			if err!=nil { perr(F("ERROR stdin pipe Copy %v", err)) }
			err = stdinpipe.Close()
			if err!=nil { perr(F("ERROR stdin pipe Close %v", err)) }
		}()
	}
	stdoutpipe, err = command.StdoutPipe()
	if err!=nil { return "", EF("command stdout pipe %v", err) }
	copyoutnotify := make(chan error)
	go copynotify(os.Stdout, stdoutpipe, copyoutnotify)
	stderrpipe, err = command.StderrPipe()
	if err!=nil { return "", EF("command stderr pipe %v", err) }
	copyerrnotify := make(chan error)
	go copynotify(os.Stderr, stderrpipe, copyerrnotify)
	err = command.Start()
	if err!=nil { return "", EF("command Start %v", err) }
	err = command.Wait()
	if err!=nil {
		switch err.(type) {
		case *exec.ExitError:
			exiterr := err.(*exec.ExitError)
			status = F("%d", exiterr.ExitCode())
		default:
			return "", EF("Wait %v", err)
		}
	}
	return status, nil
}

func run(cmds string, cmd []string, stdin io.Reader) (status string, err error) {
	if cmds=="" && len(cmd)==0 { return "", EF("cmds and cmd empty") }
	CmdHistoryAppend(cmds)
	//fmt.Fprint(os.Stderr, NL)
	perr(TermUnderline(F("host=%s user=%s hs --", HostAddr, USER) + TAB + cmds))
	if HostAddr=="" {
		return localrun(cmds, cmd, stdin)
	} else {
		return sshrun(cmds, cmd, stdin)
	}
}

func CmdHistoryAppend(cmds string) {
	tnow := time.Now()
	CmdHistory = append(CmdHistory, CmdHistoryRecord{tnow, cmds})
	if len(CmdHistory) > CmdHistoryMax {
		CmdHistory = CmdHistory[len(CmdHistory)-CmdHistoryMax:]
	}
	f, err := os.OpenFile(CmdHistoryPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil { perr(F("WARNING OpenFile [%s] %v", CmdHistoryPath, err)) }
	_, err = f.WriteString("<"+fmttime(tnow)+">"+TAB+cmds+NL)
	if err != nil { perr(F("WARNING WriteString %v", err)) }
	f.Close()
}

func fmttime(t time.Time) string {
	ts := F(
		"%d:%02d%02d:%02d%02d",
		t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(),
	)
	// https://pkg.go.dev/time#Time.Zone
	if _, tzoffset := t.Zone(); tzoffset==0 { ts += "+" } else { ts += "-" }
	return ts
}

func fmtdur(td time.Duration) string {
	tdays, tsecs := uint64(td.Seconds())/(24*3600), uint64(td.Seconds())%(24*3600)
	ts := seps(tsecs, 2) + "s"
	if tdays>0 {
		ts = seps(tdays, 2) + "d" + SEP + ts
	}
	return ts
}

func fmtdursec(t uint64) string {
	tdays, tsecs := t/(24*3600), t%(24*3600)
	//ts := seps(tsecs, 2) + "s"
	ts :=F("%ds", tsecs)
	if tdays>0 {
		//ts = seps(tdays, 2) + "d" + SEP + ts
		ts = F("%dd", tdays) + ts
	}
	return ts
}

func seps(i uint64, e int) (s string) {
	if e < 1 { return SEP+"🖕🏽"+SEP }
	var rr [28]rune // 2**64 = 18,446,744,073,709,551,616
	var sep rune = []rune(SEP)[0]
	urr := []rune(strconv.FormatUint(i, 10))
	j := len(rr)-1
	for i := len(urr)-1 ; i>=0 ; i-- {
		if (len(urr)-1-i)%e==0 { rr[j] = sep ; j-- ; }
		rr[j] = urr[i] ; j-- ;
	}
	return string(rr[j+1:])
}

func perr(msgtext string) {
	if strings.HasPrefix(msgtext, "DEBUG ") && !DEBUG { return }
	if strings.HasPrefix(msgtext, "VERBOSE ") && !(VERBOSE||DEBUG) { return }
	tnow := time.Now().Local()
	ts := "<" + fmttime(tnow) + ">"
	fmt.Fprint(os.Stderr, ts+" "+msgtext+NL)
}

func AtonString(s string) (t string) {
	t = s
	t = strings.ReplaceAll(t, "[", "[[")
	t = strings.ReplaceAll(t, "]", "[]")
	t = strings.ReplaceAll(t, NL, "[\\n")
	t = strings.ReplaceAll(t, CR, "[\\r")
	t = strings.ReplaceAll(t, "\x1b", "[\\e")
	return t
}
func AtonStrings(ss []string) (t string) {
	for _, s := range ss { t += "["+AtonString(s)+"]" }
	return t
}




