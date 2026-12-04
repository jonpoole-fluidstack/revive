package calls

import "dep"

func ignored() {
	dep.F() // want `unhandled-error: Unhandled error in call to function dep.F`
}

func disabled() {
	//revive:disable-next-line:unhandled-error
	dep.F()
}
