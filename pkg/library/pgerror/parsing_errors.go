package pgerror

import "errors"

var (
	DuplicatePrimaryKey = errors.New("primary key was already exists")
)
