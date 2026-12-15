package messagio

// Channels is the declared reporting channel set, in the order of
// contracts/v1/message-list.schema.json. channels_test.go fails when the contract moves.
var Channels = []string{"SMS", "LMS", "MMS", "ALIMTALK", "FRIENDTALK", "RCS", "NAVERTALK"}

// BodyByteCeilings is the largest stored body each channel admits, as the contract declares.
var BodyByteCeilings = map[string]int64{
	"SMS": 2000, "LMS": 2000, "MMS": 2000, "ALIMTALK": 4000, "FRIENDTALK": 4000, "RCS": 2000, "NAVERTALK": 4000,
}

var channelSet = setOf(Channels...)
