package main

import (
	"fyne.io/fyne/v2/app"
)

func main() {
	a := app.New()
	sc := NewScanner(a)
	sc.init()
	sc.run()
}
