package payload

// SubscribeEntry has an optional version word: the unversioned form starts
// with Disable, while versioned entries start with their class version.
var subscribeCodec = codecClass{
	base: SubscribeBase, versions: SubscribeVersions,
	optionalVersion: true, optionalVersionAtOrAbove: subscribeVersioned,
	fields: []codecField{
		pvScalar("Disable"), pvScalar("Action"), pvText("Name"),
	},
}

func init() { compileCodecWordPlan(&subscribeCodec) }
