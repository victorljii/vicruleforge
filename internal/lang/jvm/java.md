## Writing ast-grep rules for Java

- A `method_invocation` has fields `object` (optional receiver), `name` and `arguments`.
  For a call pattern use `context: 'class C { void f() { $OBJ.save($$$ARGS); } }'`
  with `selector: method_invocation`. A trailing semicolon belongs to `expression_statement`.
- A traditional `for_statement` and an `enhanced_for_statement` are different kinds.
  To cover both, put an `any` of the two kinds inside `inside`, with `stopBy: end`
  to search past the enclosing block. Consider a `lambda_expression` boundary
  when the convention only covers code executed directly in the loop.
- `$X` matches one node; `$$$ARGS` matches zero or more arguments. Use uppercase names.
- Examples may have synthetic class and method wrappers. Do not depend on their names.
  A receiver name alone cannot prove its type or what another method does.
