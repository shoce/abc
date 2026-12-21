/*
HISTORY
016/0608 v1
020/1106 print only file name by default, add options -r, -s, -t, -m, -l
021/0329 add cid printing
021/1026 add -1 option
*/
/*
INSTALL
ln l ls
ln l lt
ln l ll
ln l lr
ln l lsr
ln l lst
ln l lts
ln l llr
ln l lq
ln l lsq
*/
/*
GoGet
GoBuildNull
GoBuild
GoRun
*/
package main
import (
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	cid "github.com/ipfs/go-cid"
	mh "github.com/multiformats/go-multihash"
	slices "golang.org/x/exp/slices"
)
const (
	NL  = "\n"
	TAB = "\t"
	SEP = ","
	ReadDirN = 9999
)
var (
	VERSION string
	DEBUG   bool
	TERM string
	Qompact bool
	Recursive bool
	ShowSymlink bool
	ShowSize bool
	ShowTime bool
	ShowPerm bool
	ShowOwner bool
	ShowCid bool
	Sort func(a, b fs.DirEntry) int = SortName
	args = os.Args
	F = fmt.Sprintf
	FI = strconv.FormatInt
	EF = fmt.Errorf
	pout = fmt.Print
	exit = os.Exit
)
func perr(msg string) (int, error) {
	if strings.HasPrefix(msg, "DEBUG") && ! DEBUG { return 0, nil }
	return fmt.Fprint(os.Stderr, msg)
}

func printinfo(path string, info os.FileInfo) (err error) {
	if path=="" { return EF("path string empty") }
	var s string
	if Qompact {
		s = filepath.Base(path)
	} else {
		s = path
	}
	s = strings.ReplaceAll(s, TAB, "\\\t")
	var finfo os.FileInfo = info
	if finfo.Mode().IsDir() && s[len(s)-1]!=os.PathSeparator {
		s += string(os.PathSeparator)
	} 
	if fperm := finfo.Mode().Perm(); fperm&0111 != 0 {
		s = TermBold(s)
		//s = TermItalic(s)
		//s = TermUnderline(s)
	}
	if ShowSymlink && (finfo.Mode()&os.ModeSymlink) != 0 {
		finfo, err = os.Lstat(path)
		if err!=nil { return err }
		var linkpath string
		linkpath, err = os.Readlink(path)
		if err!=nil { return err }
		s += TAB + F("symlink[%s]", linkpath)
	}
	if ShowSize && !finfo.Mode().IsDir() {
		s += TAB + F("size<%s>", seps(int(finfo.Size()), 3))
	}
	if ShowSize && finfo.Mode().IsDir() {
		s += TAB + "size<dir>"
	}
	if ShowTime {
		s += TAB + "mtime<" + fmttime(finfo.ModTime()) + ">"
	}
	if ShowPerm {
		s += TAB + F("perm<%04o>", finfo.Mode().Perm())
	}
	if ShowOwner {
		var fstatuid, fstatgid string
		if fstat, ok := finfo.Sys().(*syscall.Stat_t); ok {
			fstatuid = FI(int64(fstat.Uid), 10)
			fstatgid = FI(int64(fstat.Gid), 10)
		} else {
			fstatuid = "?"
			fstatgid = "?"
		}
		s += TAB + F("uid<%s> gid<%s>", fstatuid, fstatgid)
	}
	if ShowCid && !finfo.IsDir() && (info.Mode()&os.ModeSymlink==0) {
		f, err := os.Open(path)
		if err != nil {
			perr(F("ERROR %v", err)+NL)
			return err
		}
		defer f.Close()
		fmh, err := mh.SumStream(f, mh.SHA2_256, -1)
		if err != nil {
			perr(F("ERROR %v", err)+NL)
			return err
		}
		c := cid.NewCidV1(cid.Raw, fmh)
		s += TAB + F("cid[%s]", c)
	}
	if Qompact {
		pout("["+s+"]"+TAB+TAB)
	} else {
		pout(s+NL)
	}
	return nil
}

func walkprintinfo(path string, info os.FileInfo, err error) error {
	if err!=nil {
		perr(F("ERROR %v", err)+NL)
		return err
	}
	if err2:=printinfo(path, info); err2!=nil {
		perr(F("ERROR %v", err2)+NL)
		return err2
	}
	return nil
}

func list(path string) error {
	var listdir bool
	if strings.HasSuffix(path, "/") { listdir = true }
	path, err := filepath.Abs(path)
	if err!=nil { return err }
	pathstat, err := os.Lstat(path)
	if err!=nil { return err } 
	if (pathstat.Mode()&os.ModeSymlink)!=0 {
		linktargetpath, err := os.Readlink(path)
		if err!=nil { return err }
		if !filepath.IsAbs(linktargetpath) {
			linktargetpath = filepath.Clean(filepath.Join(filepath.Dir(path), linktargetpath))
		}
		linktargetstat, err := os.Lstat(linktargetpath)
		if err!=nil { return err }
		if !linktargetstat.Mode().IsDir() && listdir {
			return EF("[%s] symlink[%s] is not a dir", path, linktargetpath)
		}
	} else if !pathstat.Mode().IsDir() && listdir {
		return EF("[%s] is not a dir", path)
	}
	if Recursive {
		err = filepath.Walk(path, walkprintinfo)
		if err!=nil { return err }
	} else if listdir {
		if !Qompact {
			err = printinfo(path, pathstat)
			if err!=nil { return err }
		}
		// https://pkg.go.dev/os#Open
		d, err := os.Open(path)
		if err!=nil { return err }
		defer d.Close()
		for {
			// https://pkg.go.dev/os#File.ReadDir
			ee, err := d.ReadDir(ReadDirN)
			if err==io.EOF { break }
			if err!=nil { return err }
			slices.SortFunc(ee, Sort)
			for _, e := range ee {
				ename := e.Name()
				fstat, err := e.Info()
				if err!=nil { return err }
				fpath := filepath.Join(path, ename)
				printinfo(fpath, fstat)
			}
		}
	} else {
		err = printinfo(path, pathstat)
		if err!=nil { return err }
	}
	if Qompact {
		pout(NL)
	}
	return nil
}

func SortName(a, b fs.DirEntry) int {
	// https://pkg.go.dev/strings#Compare
	an, bn := a.Name(), b.Name()
	ai, aierr := strconv.ParseInt(an, 16, 64)
	bi, bierr := strconv.ParseInt(bn, 16, 64)
	if aierr==nil && bierr==nil {
		if ai<bi { return -1 }
		if ai==bi { return 0 }
		return 1
	}
	return strings.Compare(an, bn)
	if len(an)!=len(bn) {
		if len(an)<len(bn) { return -1 }
		return 1
	}
	for i, _ := range an {
		if an[i]<bn[i] { return -1 }
		if an[i]==bn[i] { continue }
		if an[i]>bn[i] { return 1 }
	}
	return 0
}

func SortTime(a, b fs.DirEntry) int {
	// https://pkg.go.dev/fs#DirEntry
	ainfo, err := a.Info()
	if err!=nil { return 0 }
	binfo, err := b.Info()
	if err!=nil { return 0 }
	at, bt := ainfo.ModTime(), binfo.ModTime()
	// https://pkg.go.dev/time#Time.Compare
	return at.Compare(bt)
}

func SortSize(a, b fs.DirEntry) int {
	// https://pkg.go.dev/fs#DirEntry
	aisdir, bisdir := a.IsDir(), b.IsDir()
	if aisdir&&bisdir { return SortName(a, b) }
	if aisdir&&!bisdir { return -1 }
	if bisdir&&!aisdir { return 1 }
	ainfo, err := a.Info()
	if err!=nil { return 0 }
	binfo, err := b.Info()
	if err!=nil { return 0 }
	asz, bsz := ainfo.Size(), binfo.Size()
	if asz==bsz { return SortName(a, b) }
	if asz<bsz { return -1 }
	return 1
}

func init() {
	if len(args)==2 && args[1]=="-version" {
		pout(VERSION+NL)
		exit(0)
	}
	if v:=os.Getenv("DEBUG"); v!="" { DEBUG=true }
	if v:=os.Getenv("TERM"); v!="" { TERM=v }
}

func main() {
	var err error
	
	cmdname := filepath.Base(args[0])
	perr(F("DEBUG cmd name [%s]", cmdname)+NL)
	switch cmdname {
	case "l":
	case "ls":
		ShowSymlink = true
		ShowSize = true
		Sort = SortSize
	case "lsr":
		Recursive = true
		ShowSymlink = true
		ShowSize = true
		Sort = SortSize
	case "lst":
		ShowSymlink = true
		ShowSize = true
		ShowTime = true
		Sort = SortTime
	case "lt":
		ShowTime = true
		Sort = SortTime
	case "lts":
		ShowSymlink = true
		ShowSize = true
		ShowTime = true
		Sort = SortSize
	case "lr":
		Recursive = true
	case "ll":
		ShowSymlink = true
		ShowSize = true
		ShowTime = true
		ShowPerm = true
		ShowOwner = true
		//ShowCid = true
	case "llr":
		Recursive = true
		ShowSymlink = true
		ShowSize = true
		ShowTime = true
		ShowPerm = true
		ShowOwner = true
		//ShowCid = true
	case "lq":
		Qompact = true
	case "lsq":
		Qompact = true
		ShowSymlink = true
		ShowSize = true
		Sort = SortSize
	default:
		perr(F("ERROR invalid cmd name [%s]", cmdname)+NL)
		exit(1)
	}
	
	args = args[1:]
	perr(F("DEBUG args %#v", args)+NL)
	var n int
	for _, a := range args {
		if a!="" {
			args[n] = a
			n++
		}
	}
	args = args[:n]
	perr(F("DEBUG n <%d> args %#v", n, args)+NL)
	n = 0
	for _, a := range args {
		if !strings.HasPrefix(a, "-") { break }
		switch a {
		case "--":
			break
		case "-r", "-recursive":
			Recursive = true
		case "-s", "-size":
			ShowSymlink = true
			ShowSize = true
			Sort = SortSize
		case "-t", "-time":
			ShowTime = true
			Sort = SortTime
		case "-p", "-perm":
			ShowPerm = true
		case "-o", "-owner":
			ShowOwner = true
			//Sort = SortOwner
		case "-l", "-long":
			ShowSymlink = true
			ShowSize = true
			ShowTime = true
			ShowPerm = true
			ShowOwner = true
		case "-c", "-cid":
			ShowCid = true
		case "-sl", "-symlink":
			ShowSymlink = true
		case "-1", "-pathonly":
			ShowSymlink = false
			ShowSize = false
			ShowTime = false
			ShowPerm = false
			ShowOwner = false
			ShowCid = false
		case "-q", "-qompact":
			Qompact = true
		default:
			perr(F("ERROR invalid option [%s]", a)+NL)
			exit(1)
		}
		n++
	}
	perr(F("DEBUG n <%d> args %#v", n, args)+NL)
	
	var paths []string
	if n <= len(args) { paths = args[n:] }
	perr(F("DEBUG paths %#v", paths)+NL)
	if len(paths)==0 { paths = append(paths, "./") }
	var errerr error
	for _, p := range paths {
		err = list(p)
		if err!=nil {
			errerr = err
			perr(F("ERROR %v", err)+NL)
		}
	}
	if errerr!=nil { exit(1) }
}

func TermBold(s string) string {
	if TERM=="" { return s }
	return "\033[1m" + s + "\033[0m"
}
func TermItalic(s string) string {
	if TERM=="" { return s }
	return "\033[3m" + s + "\033[23m"
}
func TermUnderline(s string) string {
	if TERM=="" { return s }
	return "\033[4m" + s + "\033[24m"
}

func fmttime(t time.Time) (ts string) {
	ts = F("%d:%02d%02d:%02d%02d", t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute())
	if _, tzoffset := t.Zone(); tzoffset==0 { ts += "+" } else { ts += "-" }
	return
}

func seps(i, e int) string {
	ee := int(math.Pow(10, float64(e)))
	if i < ee { return FI(int64(i%ee), 10) }
	f := "%0"+FI(int64(e), 10)+"d"
	return seps(i/ee, e)+SEP+F(f , i%ee)
}



