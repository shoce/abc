/*
INSTALL
ln -s g gv
ln -s g gr
ln -s g gvr
*/
/*
HISTORY
026/0519 func argss()
*/
/*
GoGet 
GoFmt 
GoBuildNull 
GoBuild
*/

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)
const (
	NL   = "\n"
	SPAC = "    "
	ScannerBufferSize = 1 << 20 //ae:>>
)
var (
	PNAME string
	SS    []string
	RR    []*regexp.Regexp
	RegexpMatch = false
	InvertMatch = false
	F = fmt.Sprintf
	pout = fmt.Print
	exit = os.Exit
	args = os.Args[1:]
)
func argss() (aa []string) {
	aa = args
	fd3 := os.NewFile(3, "fd3")
	if fd3 == nil { perr("ERROR NewFile <3>"); return; }
	defer fd3.Close()
	bb, _ := io.ReadAll(fd3)
	if len(bb)==0 { return; }
	if len(bb)==1 && bb[0]=='\n' { return; }
	// https://pkg.go.dev/strings#Split
	aa = strings.Split(string(bb), NL)
	// ae:<
	if len(aa)>0 && aa[len(aa)-1]=="" { aa = aa[:len(aa)-1] }
	return
}
func perr(msg string) { fmt.Fprint(os.Stderr, msg+NL) }
func main() {
	var err error
	var exitstatus int
	PNAME = filepath.Base(os.Args[0])
	SS = argss()
	perr(F("DEBUG SS ([%s])", strings.Join(SS, "][")))
	if len(SS) < 1 {
		switch PNAME {
		case "g":
			perr("USAGE g S" + NL +
				SPAC + "S is a literal string")
		case "gr":
			perr("USAGE gr R" + NL +
				SPAC + "R is a regexp")
		case "gv":
			perr("USAGE gv S" + NL +
				SPAC + "S is a literal string")
		case "gvr":
			perr("USAGE gvr R" + NL +
				SPAC + "R is a regexp")
		}
		exit(1)
	}
	if PNAME == "gv" || PNAME == "gvr" {
		InvertMatch = true
	}
	if PNAME == "gr" || PNAME == "gvr" {
		RegexpMatch = true
		for _, S := range SS {
			R, err := regexp.Compile(S)
			if err!=nil {
				perr(F("ERROR regular expression [%s] compile %v", S, err))
				exit(1)
			}
			RR = append(RR, R)
		}
	}
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(nil, ScannerBufferSize)
	var line string
	exitstatus = 1
	if RegexpMatch {
		// https://pkg.go.dev/regexp#Regexp.MatchString
		for scanner.Scan() {
			line = scanner.Text()
			if InvertMatch {
				match := false
				for _, R := range RR {
					if R.MatchString(line) { match = true }
				}
				if ! match {
					exitstatus = 0
					pout(line+NL)
				}
			} else {
				for _, R := range RR {
					if R.MatchString(line) {
						exitstatus = 0
						pout(line+NL)
						break
					}
				}
			}
		}
	} else {
		// https://pkg.go.dev/strings#Contains
		for scanner.Scan() {
			line = scanner.Text()
			if InvertMatch {
				match := false
				for _, S := range SS {
					if strings.Contains(line, S) { match = true }
				}
				if ! match {
					exitstatus = 0
					pout(line+NL)
				}
			} else {
				for _, S := range SS {
					if strings.Contains(line, S) {
						exitstatus = 0
						pout(line+NL)
						break
					}
				}
			}
		}
	}
	err = scanner.Err()
	if err!=nil {
		perr(F("ERROR reading input %v", err))
		exit(1)
	}
	exit(exitstatus)
}

