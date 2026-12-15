package skills

// Keep previous SHA-256 digests for each path when shipping new bundles.
// Only these exact versions are eligible for replacement. Never take a list
// of files to overwrite or a claim of ownership from the target checkout.
var stock = map[string][]string{
	"sdlc-intent/SKILL.md":           {"aaa784dc06ff63865b58fc61e444c7b7af8484a35743d1004727a4e986260225", "c026f318ae3bc2158fd52071285fa10d120e1d501e76ca023fd77bb5fc8b4496"},
	"sdlc-intent/agents/openai.yaml": {"0b018c092401be128f580bea8980853f936ec16ae3ae8ecd7760be1da043d69a"},
	"sdlc-intent/assets/INTENT.md":   {"9dc512cbebea5baac8ee2d0ad583794ed3b91d96c50d1e35d3efdb33893656b8"},
	"sdlc-plan/SKILL.md":             {"84b68f729f673b0c1fade7f113182c5ab44af88d6d6b6bbaedcdaaeb50056c3b", "d9ac423c1802264eeaf2d2bcac1b790d5ca5b2b8462354d71113066491e62fb5"},
	"sdlc-plan/agents/openai.yaml":   {"3c6f6153189b5714a22fa1bc67aabebded6d05ef32da66405166b2af8c25832c"},
	"sdlc-plan/assets/PLAN.md":       {"c668691b504def55ce1bb9e120fcaca1426b6deca9411cbe2f2a53a01933a175", "3436aa8698c1716f2db31b73d4b4a2ecbff9236fab160f119ab25eb33e224a4b"},
	"sdlc-spec/SKILL.md":             {"2954290b9f3609e07a6aeac21d20d9c9dab502f28843ff8c25a05a0d26c363d0", "3812682955df66154bf6d9ac2f6444eb15f1343c33c6bf099e884ca70e0a14f9"},
	"sdlc-spec/agents/openai.yaml":   {"27860c24e7c6633eeb91cd040702a9ad8095b1cfcb85992fb6501fbe84523e18"},
	"sdlc-spec/assets/SPEC.md":       {"aab409b2d754be301eb894a463bb735930cd63293906c4ee5a94771f63565c9b", "236147b9dc19b453926a1872ef65a1a8536afe9d102e2da08a433150c3b0fbbf"},
}
