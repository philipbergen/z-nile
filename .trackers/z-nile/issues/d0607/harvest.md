# harvest
- note d0607 is a defect of f0428's Init tests: their control steps appended HOME to os.Environ(), so a session's GIT_CONFIG_GLOBAL or GIT_CONFIG_COUNT hid the fixture's global config (erred zz-execute): zz-execute/go-test-fixtures-isolate-git-and-the-session
