package handlers

import (
	"net/http"
)

func HomeHandler(w http.ResponseWriter, r *http.Request) {
	if claim := optionalUserSession(r); claim != nil {
		http.Redirect(w, r, afterSignin(r, claim.ID), http.StatusSeeOther)
		return
	}
	renderAuthPage(w, r, "", "")
}
