// Package modtest holds the checks that look at the whole z-nile Go module (f0615), as package tests: every test is
// parallel or says why it is not (`// serial: <reason>`), every test that reads outside its package names what covers
// it (`// affected: <list>`) so the affected selector (internal/goaffected) selects it, and every package that builds
// fixture templates cleans them up. internal/goaffected adds this package to every Go change, so a new test file or
// package meets the rules in the affected gate. The package has no code of its own.
package modtest
