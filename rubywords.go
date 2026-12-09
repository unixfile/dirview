package dirview

// The Ruby lexer's word lists, copied from chroma v2.27.0's
// lexers/embedded/ruby.xml. A word written with \? there ends in ? here.

var (
	// rbKeywords is the keyword rule, each followed by \b.
	rbKeywords = setOf(
		"defined?", "return", "ensure", "rescue", "unless", "undef", "until", "break", "begin", "elsif", "super",
		"alias", "while", "retry", "BEGIN", "raise", "yield", "redo", "next", "case", "when", "then", "else",
		"end", "for", "END", "do", "if", "in",
	)
	// rbPseudo is the KeywordPseudo rule.
	rbPseudo = setOf(
		"module_function", "attr_accessor", "attr_reader", "attr_writer", "initialize", "protected", "include",
		"private", "extend", "public", "raise", "false", "catch", "throw", "attr", "loop", "true", "new", "nil",
	)
	// rbBuiltinsQ is the NameBuiltin rule whose words take a ?.
	rbBuiltinsQ = setOf(
		"protected_method_defined", "private_method_defined", "public_method_defined", "method_defined",
		"const_defined", "block_given", "instance_of", "respond_to", "iterator", "autoload", "kind_of", "tainted",
		"include", "frozen", "equal", "is_a", "nil", "eql",
	)
	// rbBuiltins is the NameBuiltin rule after no dot.
	rbBuiltins = setOf(
		"protected_instance_methods", "private_instance_methods", "public_instance_methods",
		"instance_variable_set", "instance_variable_get", "private_class_method", "public_class_method",
		"instance_variables", "protected_methods", "singleton_methods", "included_modules", "instance_methods",
		"global_variables", "private_methods", "local_variables", "instance_method", "class_variables",
		"public_methods", "const_defined?", "set_trace_func", "method_missing", "const_missing", "instance_eval",
		"module_eval", "untrace_var", "class_eval", "trace_var", "const_get", "readlines", "ancestors",
		"constants", "const_set", "object_id", "readline", "autoload", "__send__", "untaint", "methods", "display",
		"Integer", "sprintf", "inspect", "require", "syscall", "at_exit", "binding", "extend", "printf", "lambda",
		"__id__", "String", "callcc", "method", "select", "format", "system", "freeze", "caller", "raise", "Float",
		"print", "throw", "taint", "clone", "srand", "Array", "abort", "split", "catch", "chomp", "sleep", "open",
		"puts", "putc", "fork", "fail", "trap", "exit", "scan", "getc", "self", "send", "eval", "gets", "exec",
		"gsub", "proc", "load", "loop", "chop", "warn", "hash", "test", "name", "to_a", "rand", "to_s", "sub",
		"dup", "id", "p",
	)
)
