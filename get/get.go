// perr(
/*
HISTORY
20/1212 v1
*/
/*
USAGE
get get-file-test
*/
/*
GoBuildNull
GoBuild
GoRun go.mod
*/

package main
import (
	"fmt"
	"io"
	"os"
)
const (
	NL = "\n"
)
var (
	F = fmt.Sprintf
	exit = os.Exit
	args = os.Args[1:]
)

func perr(msg string) { fmt.Fprint(os.Stderr, msg+NL) }

func main() {
	var err error
	var path string

	if len(args) == 1 {
		path = args[0]
	} else {
		perr("USAGE get path")
		exit(1)
	}

	var f *os.File
	f, err = os.Open(path)
	if err!=nil {
		perr(F("ERROR %v", err))
		exit(1)
	}
	defer f.Close()

	var s os.FileInfo
	s, err = f.Stat()
	if err!=nil {
		perr(F("ERROR %v", err))
		exit(1)
	}
	if s.IsDir() {
		perr(F("ERROR %s is a directory", path))
		exit(1)
	}

	_, err = io.Copy(os.Stdout, f)
	if err!=nil {
		perr(F("ERROR %v", err))
		exit(1)
	}
}
