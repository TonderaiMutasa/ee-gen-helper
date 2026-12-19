package main

import "fmt"

// Windows for people: native message boxes on Windows (MessageBoxW) and Mac (osascript). With --console
// (testing, and Linux) everything is printed instead and questions are answered yes.

func alert(title, msg string) {
	if O.console {
		fmt.Println(msg)
		return
	}
	nativeAlert(title, msg)
}

func confirm(title, msg string) bool {
	if O.console {
		fmt.Println(msg, "(yes)")
		return true
	}
	return nativeChoose(title, msg, "No", "Yes") == "Yes"
}

func okCancel(title, msg string) bool {
	if O.console {
		return true
	}
	return nativeChoose(title, msg, "Cancel", "OK") == "OK"
}

// choose shows two buttons and returns the label pressed (b is the default).
func choose(title, msg, a, b string) string {
	if O.console {
		fmt.Println(msg)
		return b
	}
	return nativeChoose(title, msg, a, b)
}
