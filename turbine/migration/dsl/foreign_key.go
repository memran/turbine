package dsl

type ForeignKeyDef struct {
	Column     string
	References string
	On         string
	OnDelete   string
	OnUpdate   string
}
