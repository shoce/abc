/*
HISTORY
026/1205	v1
*/
/*
GoBuildNull
GoRun
GoBuild
*/
package main
import (
	"fmt"
	"time"
	"math"
	"os"
	"strings"
	"strconv"
	"io"
	"golang.org/x/text/transform"
)
const (
	SP = " "
	SPAC = "    "
	TAB = "\t"
	NL = "\n"
	CR = "\r"
	SEP = ","
)
var (
	F = fmt.Sprintf
	FI = strconv.FormatInt
	EF = fmt.Errorf
	pout = fmt.Print
	exit = os.Exit
	args = os.Args[1:]
)

func AtonString(tt string) (aton string) {
	aton = tt
	aton = strings.ReplaceAll(aton, "[", "[[")
	aton = strings.ReplaceAll(aton, CR, "[\\r")
	aton = strings.ReplaceAll(aton, NL, "[\\n")
	aton = strings.ReplaceAll(aton, "]", "[]")
	return aton
}
func AtonMultiline(tt string) (aton string) {
	aton = tt
	aton = strings.ReplaceAll(aton, "[", "[[")
	aton = strings.ReplaceAll(aton, "]", "[]")
	return aton
}

func fmttime(t time.Time) (ts string) {
	ts = F(
		"%d:%02d%02d::%02d%02d",
		t.Year()%1000, t.Month(), t.Day(), t.Hour(), t.Minute(),
	)
	// https://pkg.go.dev/time#Time.Zone
	if _, tzoffset := t.Zone(); tzoffset==0 { ts += "+" } else { ts += "-" }
	return ts
}

func seps(i, e int) string {
	ee := int(math.Pow(10, float64(e)))
	if i < ee { return FI(int64(i%ee), 10) }
	f := "%0"+FI(int64(e), 10)+"d"
	return seps(i/ee, e)+SEP+F(f , i%ee)
}

func perr(msg string) {
	tnow := time.Now()
	fmt.Fprint(os.Stderr, "<"+fmttime(tnow)+">"+SP+msg+NL)
}

type AtonTransformer struct{ transform.NopResetter }

func (AtonTransformer) Transform(dst, src []byte, ateof bool) (ndst, nsrc int, err error) {
	for nsrc < len(src) {
		var rep string
		switch src[nsrc] {
		case '[': rep = "[["
		/*
		case '\r': rep = "[\\r"
		case '\n': rep = "[\\n"
		*/
		case ']': rep = "[]"
		}
		if rep=="" {
			if ndst >= len(dst) {
				return ndst, nsrc, transform.ErrShortDst
			}
			dst[ndst] = src[nsrc]
			ndst++
		} else {
			if ndst+len(rep) > len(dst) {
				return ndst, nsrc, transform.ErrShortDst
			}
			ndst += copy(dst[ndst:], rep)
		}
		nsrc++
	}
	return ndst, nsrc, nil
}

func AtonFile(fpath string) (aton string, err error) {
	var atonsb strings.Builder
	atonsb.WriteString("["+AtonString(fpath)+"]")
	atonsb.WriteString(TAB)
	var f *os.File
	f, err = os.Open(fpath)
	if err!=nil { return aton, err }
	defer f.Close()
	var fstat os.FileInfo
	fstat, err = f.Stat()
	if err!=nil { return aton, err }
	atonsb.WriteString("mtime<" + fmttime(fstat.ModTime()) + ">")
	atonsb.WriteString(TAB)
	atonsb.WriteString(F("perm<%04o>", fstat.Mode().Perm()))
	atonsb.WriteString(TAB)
	if fstat.IsDir() {
		atonsb.WriteString("size<dir>")
	} else {
		atonsb.WriteString(F("size<%s>", seps(int(fstat.Size()), 3)))
	}
	atonsb.WriteString(TAB)
	if fstat.IsDir() {
	} else {
		atonsb.WriteString("[-"+NL)
		fatonreader := transform.NewReader(f, AtonTransformer{})
		_, err = io.Copy(&atonsb, fatonreader)
		if err!=nil { return aton, err }
		atonsb.WriteString("]")
	}
	atonsb.WriteString(NL)
	aton = atonsb.String()
	return aton, nil
}

func main() {
	var err error
	var fpath string
	var faton string
	for _, fpath = range args {
		faton, err = AtonFile(fpath)
		if err!=nil { perr(F("ERROR %v", err)); exit(1); }
		pout(faton)
		//pout(NL)
	}
}

