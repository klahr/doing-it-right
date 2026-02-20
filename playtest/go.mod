module git.sr.ht/~klahr/doing-it-right/playtest

go 1.25.7

require (
	git.sr.ht/~klahr/doing-it-right/protocol v0.0.0
	git.sr.ht/~klahr/doing-it-right/server v0.0.0
)

replace (
	git.sr.ht/~klahr/doing-it-right/protocol => ../protocol
	git.sr.ht/~klahr/doing-it-right/server => ../server
)
