package museum

// The natural history quiz cases, transcribed from
// upstream world/data/natural-history-quiz.json
// (rsprox captures: recording 1723, rev 227, the
// whole quiz from Orlando Smith to the reward):
// 14 plaques, three questions each, 2 Kudos a case.

var quizCases = []quizCase{
	{number: 1, plaque: "vm_plaque_dragon", varbit: "vm_nathis_dragon_display", title: "The Dragon (Draconis Rex)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_dragon_01", model: 25551}, {component: "vm_natural_history:vm_nathis_dragon_02", model: 25552}, {component: "vm_natural_history:vm_nathis_dragon_03", model: 25553}},
		questions: []quizQuestion{
			{question: "Approximately how many feet tall do dragons stand?", answers: [3]string{"Twelve.", "Six.", "Ten."}, correct: 0},
			{question: "What is the best defence against a dragon's attack?", answers: [3]string{"Anti dragon-breath shield.", "Rune plate.", "Cats."}, correct: 0},
			{question: "How long do dragons live?", answers: [3]string{"Fifty years.", "Forever.", "Unknown."}, correct: 2},
		}},
	{number: 2, plaque: "vm_plaque_wyvern", varbit: "vm_nathis_wyvern_display", title: "The Wyvern (Draconis Ossis)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_wyvern", model: 25565}},
		questions: []quizQuestion{
			{question: "Where have wyvern bones been found?", answers: [3]string{"Ape Atoll.", "Al Kharid.", "Asgarnia."}, correct: 2},
			{question: "How did the wyverns die out?", answers: [3]string{"Climate change.", "Disease.", "Marauding adventurers."}, correct: 0},
			{question: "Which genus does the wyvern theoretically belong to?", answers: [3]string{"Invertebrates.", "Reptiles.", "Mammals."}, correct: 1},
		}},
	{number: 3, plaque: "vm_plaque_battle_tortoise", varbit: "vm_nathis_tortoise_display", title: "The Giant Tortoise (Testudines Giganteus)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_battle_tortoise", model: 25547}},
		questions: []quizQuestion{
			{question: "What is a tortoise's favourite food?", answers: [3]string{"Sharks.", "Kebabs.", "Vegetables."}, correct: 2},
			{question: "Name the explorer who discovered the world's oldest tortoise.", answers: [3]string{"Admiral Bake.", "Captain Cook.", "Ensign Chef."}, correct: 0},
			{question: "How does the tortoise protect itself?", answers: [3]string{"Thick skin.", "Magic.", "Hard shell."}, correct: 2},
		}},
	{number: 4, plaque: "vm_plaque_lizard", varbit: "vm_nathis_lizard_display", title: "The Giant Lizard (Lacertilia Giganteus)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_lizard", model: 25557}},
		questions: []quizQuestion{
			{question: "What order do lizards belong to?", answers: [3]string{"Mammal.", "Squamata.", "Insecta."}, correct: 1},
			{question: "How does a lizard regulate body heat?", answers: [3]string{"Chilli sauce.", "Fire.", "Sunlight."}, correct: 2},
			{question: "Lizard skin is made of the same substance as?", answers: [3]string{"Hair.", "Bone.", "Wood."}, correct: 0},
		}},
	{number: 5, plaque: "vm_plaque_leech", varbit: "vm_nathis_leech_display", title: "The Giant Leech (Hirudinea Acidia)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_leech", model: 25555}},
		questions: []quizQuestion{
			{question: "How does a leech change when it feeds?", answers: [3]string{"It turns blue.", "It starts singing.", "It doubles in size."}, correct: 2},
			{question: "What is special about Morytanian leeches?", answers: [3]string{"They sing.", "They attack by jumping.", "They have legs."}, correct: 1},
			{question: "What shape is the inside of a leech's mouth?", answers: [3]string{"Star-shaped.", "'X'-shaped.", "'Y'-shaped."}, correct: 2},
		}},
	{number: 6, plaque: "vm_plaque_camel", varbit: "vm_nathis_camel_display", title: "The Camel (Camelus Bactrian)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_camel", model: 25548}},
		questions: []quizQuestion{
			{question: "Which camel byproduct is known to be very nutritious?", answers: [3]string{"Milk.", "Dung.", "Meat."}, correct: 0},
			{question: "What is produced by feeding chilli to a camel?", answers: [3]string{"An irate camel.", "Toxic dung.", "An undead bactrian."}, correct: 1},
			{question: "Where would you find an ugthanki?", answers: [3]string{"Al Kharid.", "Morytania.", "Nowhere."}, correct: 0},
		}},
	{number: 7, plaque: "vm_plaque_mole", varbit: "vm_nathis_mole_display", title: "The Giant Mole (Talpidae Wysonian)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_mole", model: 25558}},
		questions: []quizQuestion{
			{question: "What habitat do moles prefer?", answers: [3]string{"Subterranean.", "Any.", "Subaquatic."}, correct: 0},
			{question: "What is a mole's favourite food?", answers: [3]string{"Insects and other invertebrates.", "Humans and gnomes.", "Seeds and plant roots."}, correct: 0},
			{question: "Which family do moles belong to?", answers: [3]string{"The Malpidae family.", "The Talpidae family.", "The Falpidae family."}, correct: 1},
		}},
	{number: 8, plaque: "vm_plaque_penguine", varbit: "vm_nathis_penguin_display", title: "The Penguin (Spheniscidae Callidus)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_penguine", model: 25560}},
		questions: []quizQuestion{
			{question: "Which sense do penguins rely on when hunting?", answers: [3]string{"Smell.", "Taste.", "Sight."}, correct: 2},
			{question: "How do penguins keep warm?", answers: [3]string{"A layer of fat.", "Vigorous exercise.", "Magic."}, correct: 0},
			{question: "What is the preferred climate for penguins?", answers: [3]string{"Cold.", "Hot.", "Damp."}, correct: 0},
		}},
	{number: 9, plaque: "vm_plaque_terrorbird", varbit: "vm_nathis_terrorbird_display", title: "The Terrorbird (Aves Terror)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_terrorbird", model: 25564}},
		questions: []quizQuestion{
			{question: "Where do terrorbirds get most of their water?", answers: [3]string{"Streams and rivers.", "Licking trees.", "Eating plants."}, correct: 2},
			{question: "What do terrorbirds eat to aid digestion?", answers: [3]string{"Blurite.", "Stones.", "Paper."}, correct: 1},
			{question: "Who use terrorbirds as mounts?", answers: [3]string{"Dwarves.", "Gnomes.", "Goblins."}, correct: 1},
		}},
	{number: 10, plaque: "vm_plaque_kalphite_queen", varbit: "vm_nathis_kalphite_display", title: "The Kalphite Queen (Kalphiscarabeinae Pasha)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_kalphite_queen", model: 25554}},
		questions: []quizQuestion{
			{question: "Are kalphites carnivores, herbivores or omnivores?", answers: [3]string{"Omnivores.", "Herbivores.", "Carnivores."}, correct: 2},
			{question: "What is the lowest caste in kalphite society?", answers: [3]string{"Prince.", "Soldier.", "Worker."}, correct: 2},
			{question: "What are kalphites assumed to have evolved from?", answers: [3]string{"Scarab beetles.", "Penguins.", "Dragons."}, correct: 0},
		}},
	{number: 11, plaque: "vm_plaque_monkey", varbit: "vm_nathis_monkey_display", title: "The Monkey (Simiiformes Karamjan)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_monkey", model: 25559}},
		questions: []quizQuestion{
			{question: "What colour mohawk do Karamjan monkeys have?", answers: [3]string{"Red.", "Blue.", "Green."}, correct: 0},
			{question: "What have Karamjan monkeys taken a deep dislike to?", answers: [3]string{"Seaweed.", "Chilli.", "Taxes."}, correct: 0},
			{question: "Which type of primates do monkeys belong to?", answers: [3]string{"Simian.", "Hominid.", "Lagomorpha."}, correct: 0},
		}},
	{number: 12, plaque: "vm_plaque_seaslug", varbit: "vm_nathis_seaslug_display", title: "The Sea Slug (Opisthobranchia Alucinor)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_seaslugs_1", model: 25561}, {component: "vm_natural_history:vm_nathis_seaslugs_2", model: 25739}, {component: "vm_natural_history:vm_nathis_seaslugs_3", model: 25741}, {component: "vm_natural_history:vm_nathis_seaslugs_4", model: 25740}},
		questions: []quizQuestion{
			{question: "Why has the museum never examined a live sea slug?", answers: [3]string{"The sea slugs are shy.", "The researchers keep vanishing.", "Sea slugs are extinct."}, correct: 1},
			{question: "Off of which coastline would you find sea slugs?", answers: [3]string{"Karamja.", "Miscellania.", "Ardougne."}, correct: 2},
			{question: "We assume that sea slugs have a stinging organ on their soft skin - what is it called?", answers: [3]string{"Nematocysts.", "Hematocysts.", "Pematocysts."}, correct: 0},
		}},
	{number: 13, plaque: "vm_plaque_snake", varbit: "vm_nathis_snake_display", title: "The Snake (Serpentes Fellis)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_snake", model: 25563}},
		questions: []quizQuestion{
			{question: "If a snake sticks its tongue out at you, what is it doing?", answers: [3]string{"Being rude.", "Seeing how you taste.", "Seeing how you smell."}, correct: 2},
			{question: "What is snake venom adapted from?", answers: [3]string{"Ear wax.", "Stomach acid.", "Saliva."}, correct: 1},
			{question: "If some snakes use venom to kill their prey, what do other snakes use?", answers: [3]string{"Fire.", "Constriction.", "Magic."}, correct: 1},
		}},
	{number: 14, plaque: "vm_plaque_snail", varbit: "vm_nathis_snail_display", title: "The Giant Snail (Achatina Acidia Giganteus)",
		models: []quizModel{{component: "vm_natural_history:vm_nathis_snail", model: 25562}},
		questions: []quizQuestion{
			{question: "How do snails move?", answers: [3]string{"Flapping their wings.", "Contracting and stretching.", "Hopping about."}, correct: 1},
			{question: "How do Morytanian snails capture their prey?", answers: [3]string{"Aggressive marketing.", "Spitting acid.", "Hex them until they glow."}, correct: 1},
			{question: "Which of these is a snail byproduct?", answers: [3]string{"Fireproof oil.", "A musical instrument", "Snail-a-cola."}, correct: 0},
		}},
}
