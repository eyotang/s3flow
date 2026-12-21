package main

import (
	"os"

	"github.com/eyotang/s3flow/internal/objectcmd"
)

func main() { os.Exit(objectcmd.Run("md5sum", os.Args[1:], os.Stdout, os.Stderr)) }
