package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	jobBuffer   = 4096 // job channel buffer
	numWorkers  = 32   // number of worker goroutines
	maxLogLines = 300
	WIDTH       = 540
	HEIGHT      = 600
)

type Scanner struct {
	app          fyne.App
	window       fyne.Window
	dirEntry     *widget.Entry
	hexEntry     *widget.Entry
	logArea      *widget.RichText
	chooseButton *widget.Button
	startButton  *widget.Button
	quitButton   *widget.Button
	logScroll    *container.Scroll
	scanning     bool
	mu           sync.Mutex
	logLines     []string
	logDirty     bool
}

func (sc *Scanner) clearLog() {
	sc.mu.Lock()
	sc.logLines = nil
	sc.logDirty = true
	sc.mu.Unlock()
	sc.flushLog()
}

func (sc *Scanner) flushLog() {
	sc.mu.Lock()
	if !sc.logDirty {
		sc.mu.Unlock()
		return
	}
	text := strings.Join(sc.logLines, "\n")
	if text != "" {
		text += "\n"
	}
	sc.logDirty = false
	sc.mu.Unlock()

	fyne.Do(func() {
		sc.logArea.Segments = []widget.RichTextSegment{
			&widget.TextSegment{Text: text, Style: widget.RichTextStyleCodeBlock},
		}
		sc.logArea.Refresh()
		sc.logScroll.ScrollToBottom()
	})
}

func (sc *Scanner) appendLog(msg string) {
	sc.mu.Lock()
	sc.logLines = append(sc.logLines, msg)
	if len(sc.logLines) > maxLogLines {
		newLog := make([]string, maxLogLines)
		copy(newLog, sc.logLines[len(sc.logLines)-maxLogLines:])
		sc.logLines = newLog
	}
	sc.logDirty = true // mark as dirty
	sc.mu.Unlock()
}

func (sc *Scanner) showError(err error) {
	fyne.Do(func() {
		dialog.ShowError(err, sc.window)
	})
}

func (sc *Scanner) showResultDialog(found []string) {
	var d dialog.Dialog

	// Message
	icon := widget.NewIcon(theme.InfoIcon())
	msg := widget.NewLabel(fmt.Sprintf(
		"The scan done, found %d files containing the signature!", len(found),
	))
	// msg.Wrapping = fyne.TextWrapWord
	topRow := container.NewBorder(nil, nil,
		container.NewPadded(icon), nil, msg)

	// Details area
	detailText := widget.NewMultiLineEntry()
	detailText.SetText(strings.Join(found, "\n"))
	detailText.Disable()

	detailScroll := container.NewScroll(detailText)
	detailScroll.SetMinSize(fyne.NewSize(500, 200))
	detailScroll.Hide()

	// Buttons
	okBtn := widget.NewButton("OK", func() { d.Hide() })
	toggleBtn := widget.NewButton("Show Details...", nil)

	toggleBtn.OnTapped = func() {
		if detailScroll.Visible() {
			detailScroll.Hide()
			toggleBtn.SetText("Show Details...")
			d.Resize(fyne.NewSize(540, 100))
		} else {
			detailScroll.Show()
			toggleBtn.SetText("Hide Details...")
			d.Resize(fyne.NewSize(540, 300))
		}
	}

	btnRow := container.NewBorder(nil, nil, nil,
		container.NewHBox(okBtn, toggleBtn))

	content := container.NewVBox(
		topRow,
		btnRow,
		widget.NewSeparator(),
		detailScroll,
	)

	d = dialog.NewCustomWithoutButtons("SimpleScanner", content, sc.window)
	d.Resize(fyne.NewSize(540, 160))
	d.Show()
}

func (sc *Scanner) scan() {
	directory := sc.dirEntry.Text
	if !pathExists(directory) {
		sc.showError(errors.New("Cannot find the path specified"))
		fyne.Do(func() {
			sc.startButton.Enable()
		})
		return
	}
	if sc.hexEntry.Text == "" {
		sc.showError(errors.New("Hex signature cannot be empty"))
		fyne.Do(func() {
			sc.startButton.Enable()
		})
		return
	}
	hexSignature, err := hex.DecodeString(sc.hexEntry.Text)
	if err != nil {
		sc.showError(err)
		fyne.Do(func() {
			sc.startButton.Enable()
		})
		return
	}

	sc.clearLog()
	sc.scanning = true
	resultFiles := []string{}

	startTime := time.Now()
	sc.appendLog("Starting scan at " + startTime.Format("2006-01-02 15:04:05"))

	// UI Updater
	uiTicker := time.NewTicker(100 * time.Millisecond)
	uiDone := make(chan bool)
	go func() {
		for {
			select {
			case <-uiTicker.C:
				sc.flushLog()
			case <-uiDone:
				uiTicker.Stop()
				sc.flushLog() // final flush
				return
			}
		}
	}()

	// 1. Declare jobs and results
	jobs := make(chan string, jobBuffer)
	results := make(chan scanResult, jobBuffer)
	wg := sync.WaitGroup{}

	// 2. Init worker pool
	for range numWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			worker(hexSignature, jobs, results)
		}()
	}

	// 3. Push jobs
	go func() {
		scanDir(directory, jobs)
		close(jobs)
	}()

	// 4. Collect results
	go func() {
		wg.Wait()
		close(results)
	}()

	for res := range results {
		if res.err != nil {
			sc.appendLog("[ERROR] " + res.path + ": " + res.err.Error())
		} else if res.found {
			sc.appendLog("[+] " + res.path)
			resultFiles = append(resultFiles, res.path)
		} else {
			sc.appendLog("[-] " + res.path)
		}
	}

	elapsed := time.Since(startTime)
	sc.appendLog("Scan completed in " + elapsed.String())

	sc.appendLog("List of files containing signature:")
	for _, file := range resultFiles {
		sc.appendLog("  - " + file)
	}

	// Stop UI updater
	close(uiDone)

	sc.showResultDialog(resultFiles)

	sc.scanning = false

	fyne.Do(func() {
		sc.startButton.Enable()
	})
}

func NewScanner(a fyne.App) *Scanner {
	return &Scanner{
		app: a,
	}
}

func (sc *Scanner) init() {
	sc.window = sc.app.NewWindow("Simple Scanner")
	sc.window.Resize(fyne.NewSize(WIDTH, HEIGHT))
	sc.window.SetFixedSize(true)

	// Param group
	sc.dirEntry = widget.NewEntry()
	sc.dirEntry.SetText("C:/")
	sc.dirEntry.SetPlaceHolder("Select directory to scan...")

	sc.chooseButton = widget.NewButton("Choose", func() {
		dialog.ShowFolderOpen(func(uri fyne.ListableURI, err error) {
			if err != nil || uri == nil {
				return
			}
			sc.dirEntry.SetText(uri.Path())
		}, sc.window)
	})

	sc.hexEntry = widget.NewEntry()
	sc.hexEntry.SetPlaceHolder("Enter hex signature to find...")

	paramForm := widget.NewForm(
		widget.NewFormItem("Directory:", container.NewBorder(nil, nil, nil, sc.chooseButton, sc.dirEntry)),
		widget.NewFormItem("Hex signature:", sc.hexEntry),
	)
	paramGroup := widget.NewCard("Parameters", "", paramForm)
	// End param group

	// Status group
	sc.logArea = widget.NewRichText(
		&widget.TextSegment{Text: "", Style: widget.RichTextStyleCodeBlock},
	)
	// sc.logArea.Wrapping = fyne.TextWrapWord

	sc.logScroll = container.NewScroll(sc.logArea)
	sc.logScroll.SetMinSize(fyne.NewSize(500, 350))

	statusGroup := widget.NewCard("Status", "", sc.logScroll)
	// End status group

	// Buttons
	sc.startButton = widget.NewButton("Start", func() {
		func() {
			if sc.scanning {
				return
			}
			sc.startButton.Disable()
			// sc.clearLog()
			go sc.scan()
		}()
	})
	sc.quitButton = widget.NewButton("Quit", func() {
		sc.app.Quit()
	})
	btnRowRight := container.NewBorder(nil, nil, nil, container.NewHBox(sc.startButton, sc.quitButton))
	copyright := widget.NewLabel("Copyright © 2026 by vietnv")
	footer := container.NewBorder(nil, nil, copyright, btnRowRight)
	// End buttons

	content := container.NewVBox(
		paramGroup,
		statusGroup,
		widget.NewSeparator(),
		footer,
	)
	sc.window.SetContent(container.NewPadded(content))
	sc.window.CenterOnScreen()
	sc.window.SetIcon(theme.ComputerIcon())
}

func (sc *Scanner) run() {
	sc.window.ShowAndRun()
}
