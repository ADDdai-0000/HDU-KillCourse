package log

import (
	"github.com/fatih/color"
	"log"
	"os"
)

var (
	InfoColor  = color.New(color.FgGreen).SprintFunc()
	ErrorColor = color.New(color.FgRed).SprintFunc()
	console    = log.New(os.Stdout, "", log.Ldate|log.Ltime)
)

func Info(v ...interface{})  { console.Println(append([]interface{}{InfoColor("[INFO]")}, v...)...) }
func Error(v ...interface{}) { console.Println(append([]interface{}{ErrorColor("[ERROR]")}, v...)...) }
