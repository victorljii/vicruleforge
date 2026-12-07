## Writing ast-grep rules for Go (tree-sitter-go)

Common node kinds:
- Declarations: `function_declaration`, `method_declaration`, `func_literal` (anonymous function)
- Statements: `for_statement` (range loops have a `range_clause` child), `if_statement`,
  `defer_statement`, `go_statement`, `return_statement`, `short_var_declaration`,
  `assignment_statement`, `expression_statement`
- A `block` contains a `statement_list`, which contains the statements
- Expressions: `call_expression` (fields `function`, `arguments`), `selector_expression`
  (fields `operand`, `field`), `identifier`, `field_identifier`, `interpreted_string_literal`

Pitfalls:
1. A pattern such as `pkg.Func($$$ARGS)` or `pkg.Func($A)` on its own is parsed as a
   `type_conversion_expression`, so it never matches a function call. To match a call, write:
       pattern:
         context: func _() { pkg.Func($$$ARGS) }
         selector: call_expression
2. `inside` checks only the direct parent by default. Add `stopBy: end` to search all ancestors.
   `stopBy: end` also crosses anonymous functions; to stop at a function boundary use
   `stopBy: { kind: func_literal }`.
3. A pattern must parse as a single syntax node. Combine several statements with `kind` plus
   `has`, `follows` or `precedes`.
4. `$X` matches exactly one node, `$$$X` matches zero or more nodes. Metavariable names use
   uppercase letters, digits and underscores only.
5. `regex` matches the whole text of a node; anchor it with `^` and `$` for exact matches.
