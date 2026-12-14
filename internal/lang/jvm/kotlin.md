## Writing ast-grep rules for Kotlin

- Calls use `call_expression` with a `call_suffix`. Qualified calls such as `repo.save(x)`
  have a `navigation_expression` with a `navigation_suffix` and `simple_identifier`.
  Safe calls (`?.`) can differ from ordinary calls. Use the supplied tree.
- A `for_statement` has a `control_structure_body`. `items.forEach { work(it) }`
  is instead a call with a trailing `annotated_lambda` containing a `lambda_literal`.
  Only cover both forms when the convention asks for both.
- `inside` checks the direct parent unless `stopBy` is set. Use `stopBy: end` to walk
  all ancestors, or a node kind to stop at a function or lambda boundary.
- `$X` matches one node and `$$$ARGS` matches zero or more nodes. Use uppercase names.
  A call pattern can use `context: 'fun f() { println($$$ARGS) }'` and
  `selector: call_expression`. Do not depend on synthetic wrapper names.
- Extension functions are `function_declaration` nodes with a receiver. Do not assume
  type resolution, extension dispatch or analysis across function calls.
