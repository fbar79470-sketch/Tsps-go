package tutorialisland

// Step data transcribed from plugins/areas/data/
// tutorial-island.json (1,388 lines; SHA-256
// ef4492c77d6447c8bfbef1d09195b17049430633bd0707bc5c6d1a118d89b43a;
// PHASE102_PLAN.md). No verbatim JSON import: the rows below are
// Go literals generated from that file and gofmt'd.

type arrow struct {
	npc      int // -1 = none
	tile     [2]int
	hasTile  bool
	position string
	height   int
	rocks    string
}

type highlight struct {
	item  int
	style int
	arg   int
}

type stepData struct {
	value           int
	name            string
	progressOverlay int
	text            []string // nil = no text; empty non-nil = hide (JSON null)
	hideText        bool
	arrow           *arrow
	hint            int // -1 = none
	flashTab        int // -1 = none
	tabOpens        int
	highlights      []highlight
	uiHighlight     []int
	withItems       *withItems
}

type withItems struct {
	items      []int
	text       []string
	highlights []highlight
}

var steps = []stepData{
	{value: 1, name: "PAST_EXPERIENCE", progressOverlay: 0, text: []string{"Past Experience", "Before you get started, please use the open interface to select your experience with Old School RuneScape."}, hint: -1, flashTab: -1},
	{value: 2, name: "GIELINOR_TALK", progressOverlay: 0, text: []string{"Getting started", "When you're ready to get started, click on the Gielinor Guide. He is indicated by a flashing yellow arrow."}, arrow: &arrow{npc: 3308}, hint: -1, flashTab: -1},
	{value: 3, name: "OPEN_SETTINGS", progressOverlay: 0, text: []string{"Settings menu", "Please click on the flashing spanner icon found at the bottom right of your screen. This will display your settings menu."}, hint: -1, flashTab: 11, tabOpens: 7},
	{value: 7, name: "SETTINGS_OPENED", progressOverlay: 0, text: []string{"Settings menu", "On the side panel, you can now see a variety of game settings. You can also click the all settings button to see all available settings. Talk to the Gielinor Guide to continue."}, arrow: &arrow{npc: 3308}, hint: -1, flashTab: -1},
	{value: 10, name: "GIELINOR_DOOR", progressOverlay: 0, text: []string{"Moving on", "It's time to meet your first instructor. To continue, all you need to do is click on the door. It's indicated by a flashing yellow arrow. Remember, you can use your arrow keys to rotate the camera."}, arrow: &arrow{npc: -1, tile: [2]int{3098, 3107}, hasTile: true, position: "West", height: 128}, hint: 1, flashTab: -1},
	{value: 20, name: "SURVIVAL_TALK", progressOverlay: 2, hideText: true, arrow: &arrow{npc: 8503}, hint: 6, flashTab: -1},
	{value: 30, name: "OPEN_INVENTORY", progressOverlay: 2, text: []string{"You've been given an item", "To view the item you've been given, you'll need to open your inventory. To do so, click on the flashing backpack icon to the right hand side of your screen."}, hint: -1, flashTab: 3, tabOpens: 40},
	{value: 40, name: "FISH", progressOverlay: 2, text: []string{"Inventory", "This is your inventory. You can view all of your items here, including the net you've just been given. Let's use it to catch some shrimp."}, arrow: &arrow{npc: 3317}, hint: 7, flashTab: -1},
	{value: 50, name: "OPEN_SKILLS", progressOverlay: 2, text: []string{"You've gained some experience", "Click on the flashing bar graph icon near the inventory button to see your skills menu."}, hint: 8, flashTab: 1, tabOpens: 60, highlights: []highlight{{item: 2514, style: 7036, arg: 100}}},
	{value: 60, name: "SKILLS_OPENED", progressOverlay: 2, text: []string{"Skills and Experience", "On this menu you can view your skills. Your skills can be leveled up by earning experience. As you level up your skills, you will earn new unlocks. Speak to the survival expert to continue."}, arrow: &arrow{npc: 8503}, hint: -1, flashTab: -1},
	{value: 70, name: "CHOP_TREE", progressOverlay: 3, text: []string{"Woodcutting", "It's time to cook your shrimp. However, you require a fire to do that which means you need some logs. You can cut down trees using your Woodcutting skill, all you need is an axe."}, arrow: &arrow{npc: -1, tile: [2]int{3099, 3095}, hasTile: true, position: "East", height: 160}, hint: 9, flashTab: -1},
	{value: 80, name: "LIGHT_FIRE", progressOverlay: 3, text: []string{"Firemaking", "Now that you have some logs, it's time to light a fire. First, click on the tinderbox in your inventory. Then, with the tinderbox highlighted, click on the logs to use the tinderbox on them."}, hint: 5, flashTab: -1, highlights: []highlight{{item: 2511, style: 7034, arg: 0}, {item: 590, style: 7034, arg: 0}}},
	{value: 90, name: "COOK_SHRIMP", progressOverlay: 3, text: []string{"Cooking", "Now it's time to get cooking. To do so, click on the shrimp in your inventory. Then, with the shrimp highlighted, click on a fire to cook them. If you look at the top left of the screen, you'll see the instructions that you're giving to your character."}, hint: 10, flashTab: -1, highlights: []highlight{{item: 2514, style: 7034, arg: 0}}},
	{value: 120, name: "SURVIVAL_GATE", progressOverlay: 3, text: []string{"Moving on", "Well done, you've just cooked your first meal! Speak to the survival expert if you want a recap, otherwise you can move on. Click on the gate shown and follow the path. Remember, you can use your arrow keys to rotate the camera."}, arrow: &arrow{npc: -1, tile: [2]int{3089, 3092}, hasTile: true, position: "East", height: 65}, hint: -1, flashTab: -1},
	{value: 130, name: "CHEF_DOOR", progressOverlay: 4, text: []string{"Moving on", "Follow the path until you get to the door with the yellow arrow above it. Click on the door to open it. If you can't find it, try moving your camera by clicking and dragging your middle mouse button."}, arrow: &arrow{npc: -1, tile: [2]int{3079, 3084}, hasTile: true, position: "West", height: 128}, hint: -1, flashTab: -1},
	{value: 140, name: "CHEF_TALK", progressOverlay: 4, text: []string{"Cooking", "Talk to the chef to learn the more advanced aspects of Cooking such as combining ingredients!"}, arrow: &arrow{npc: 3305}, hint: -1, flashTab: -1},
	{value: 150, name: "MAKE_DOUGH", progressOverlay: 4, text: []string{"Making dough", "Dough is the base for many meals. To make dough you must mix flour with water. Talk to the master chef to get some."}, arrow: &arrow{npc: 3305}, hint: -1, flashTab: -1, withItems: &withItems{items: []int{2516, 1929}, text: []string{"Making dough", "This is the base for many meals. To make dough you must mix flour with water. To do so, click on the flour in your inventory. Then, with the flour highlighted, click on the water to combine them into dough."}, highlights: []highlight{{item: 2516, style: 7034, arg: 0}, {item: 1929, style: 7034, arg: 0}}}},
	{value: 160, name: "BAKE_BREAD", progressOverlay: 4, text: []string{"Cooking dough", "Now you have made the dough, you can bake it into some bread. To do so, just click on the indicated range."}, arrow: &arrow{npc: -1, tile: [2]int{3075, 3081}, hasTile: true, position: "East", height: 65}, hint: 11, flashTab: -1},
	{value: 170, name: "CHEF_EXIT", progressOverlay: 5, text: []string{"Moving on", "Well done! You've baked your first loaf of bread. As you gain experience in Cooking, you will be able to make other things like pies and cakes. You can now use the next door to move on. If you need a recap on anything, talk to the master chef."}, arrow: &arrow{npc: -1, tile: [2]int{3072, 3090}, hasTile: true, position: "East", height: 128}, hint: -1, flashTab: -1},
	{value: 200, name: "QUEST_DOOR", progressOverlay: 6, text: []string{"Fancy a run?", "When navigating the world, you can either run or walk. Running is faster but you can't run for long as you'll soon run out of energy. You can use the flashing orb next to the minimap to toggle running. Why not try it as you head to the next section?"}, arrow: &arrow{npc: -1, tile: [2]int{3086, 3126}, hasTile: true, position: "South", height: 128}, hint: 21, flashTab: -1},
	{value: 220, name: "QUEST_TALK", progressOverlay: 7, text: []string{"Quests", "It's time to learn about quests! Just talk to the Quest Guide to get started."}, arrow: &arrow{npc: 3312}, hint: -1, flashTab: -1},
	{value: 230, name: "OPEN_QUESTS", progressOverlay: 7, text: []string{"Quest journal", "Click on the flashing icon to the left of your inventory."}, hint: -1, flashTab: 2, tabOpens: 240},
	{value: 240, name: "QUESTS_OPENED", progressOverlay: 7, text: []string{"Quest journal", "This is your quest journal. It lists every quest in the game. Talk to the quest guide again for an explanation on how it works."}, arrow: &arrow{npc: 3312}, hint: -1, flashTab: -1},
	{value: 250, name: "QUEST_LADDER", progressOverlay: 7, text: []string{"Moving on", "It's time to enter some caves. Click on the ladder to go down to the next area."}, arrow: &arrow{npc: -1, tile: [2]int{3088, 3119}, hasTile: true, position: "Center", height: 5}, hint: -1, flashTab: -1},
	{value: 260, name: "MINING_TALK", progressOverlay: 8, text: []string{"Mining and Smithing", "Next let's get you a weapon, or more to the point, you can make your first weapon yourself. Don't panic, the mining instructor will help you. Talk to him and he'll tell you all about it."}, arrow: &arrow{npc: 3311}, hint: -1, flashTab: -1},
	{value: 300, name: "MINE_TIN", progressOverlay: 8, text: []string{"Mining", "It's quite simple really. To mine a rock, all you need to do is click on it. First up, try mining some tin."}, arrow: &arrow{npc: -1, height: 45, rocks: "tin"}, hint: 12, flashTab: -1},
	{value: 310, name: "MINE_COPPER", progressOverlay: 8, text: []string{"Mining", "Now that you have some tin ore, you just need some copper. To mine a rock, all you need to do is click on it."}, arrow: &arrow{npc: -1, height: 45, rocks: "copper"}, hint: -1, flashTab: -1},
	{value: 320, name: "SMELT", progressOverlay: 9, text: []string{"Smelting", "You now have some tin ore and some copper ore. You can smelt these into a bronze bar. To do so, just click on the indicated furnace. Try it now."}, arrow: &arrow{npc: -1, tile: [2]int{3079, 9496}, hasTile: true, position: "Center", height: 128}, hint: 13, flashTab: -1},
	{value: 330, name: "BAR_SMELTED", progressOverlay: 9, text: []string{"Smelting", "You've made a bronze bar! Speak to the mining instructor and he'll show you how to make it into a weapon."}, arrow: &arrow{npc: 3311}, hint: -1, flashTab: -1},
	{value: 340, name: "USE_ANVIL", progressOverlay: 9, text: []string{"Smithing a dagger", "To smith you'll need a hammer and enough metal bars to make the desired item, as well as a handy anvil. To start the process, click on the anvil, or alternatively use the bar on it."}, arrow: &arrow{npc: -1, tile: [2]int{3083, 9499}, hasTile: true, position: "Center", height: 50}, hint: 14, flashTab: -1},
	{value: 350, name: "SMITH_DAGGER", progressOverlay: 9, text: []string{"Smithing a dagger", "Now you have the smithing menu open, you will see a list of all the things you can make. Only the dagger can be made at your skill level; this is shown by the white text under it. You'll need to select the dagger to continue."}, arrow: &arrow{npc: -1, tile: [2]int{3083, 9499}, hasTile: true, position: "Center", height: 50}, hint: -1, flashTab: -1, uiHighlight: []int{3, 1, 20447241, -1, 7034, 0}},
	{value: 360, name: "MINING_GATE", progressOverlay: 9, text: []string{"Moving on", "Congratulations, you've made your first weapon. Now it's time to move on. Go through the gates shown by the arrow. Remember, you may need to move the camera to see your surroundings. Speak to the mining instructor for a recap at any time."}, arrow: &arrow{npc: -1, tile: [2]int{3094, 9502}, hasTile: true, position: "East", height: 128}, hint: -1, flashTab: -1},
	{value: 370, name: "COMBAT_TALK", progressOverlay: 10, text: []string{"Combat", "In this area you will find out about melee and ranged combat. Speak to the guide and he will tell you all about it."}, arrow: &arrow{npc: 3307}, hint: -1, flashTab: -1},
	{value: 390, name: "OPEN_EQUIPMENT", progressOverlay: 10, text: []string{"Equipping items", "You now have access to a new interface. Click on the flashing icon of a man, the one to the right of your backpack icon."}, hint: -1, flashTab: 4, tabOpens: 400},
	{value: 400, name: "OPEN_EQUIPMENT_STATS", progressOverlay: 10, text: []string{"Worn inventory", "This is your worn inventory. Here you can see what items you have equipped. In the bottom left corner, you will notice a flashing button with a shield and helmet on it. This button lets you view more details on what you have equipped. Click on it now."}, hint: -1, flashTab: -1},
	{value: 405, name: "EQUIP_DAGGER", progressOverlay: 10, text: []string{"Equipment stats", "You can see what items you are wearing in the worn inventory to the left of the screen, with their combined statistics on the right. Let's add something. Click your dagger to equip it."}, hint: -1, flashTab: -1, highlights: []highlight{{item: 1205, style: 7034, arg: 0}}},
	{value: 410, name: "DAGGER_EQUIPPED", progressOverlay: 10, text: []string{"Equipment stats", "You're now holding your dagger. Clothes, armour, weapons and more are equipped like this. Alternatively, you can click items directly from your inventory to equip them without opening the stats window. Speak to the combat instructor to continue."}, arrow: &arrow{npc: 3307}, hint: -1, flashTab: -1},
	{value: 420, name: "EQUIP_SWORD_SHIELD", progressOverlay: 10, text: []string{"Unequipping items", "To unequip an item, go to your worn inventory and click on the item. Alternatively, equipping a new item into the same slot will unequip the old one. Try this out now by swapping your dagger for the sword and shield that the combat instructor gave you."}, hint: -1, flashTab: -1, highlights: []highlight{{item: 1171, style: 7034, arg: 0}, {item: 1277, style: 7034, arg: 0}}},
	{value: 430, name: "OPEN_COMBAT", progressOverlay: 10, text: []string{"Combat interface", "Click on the flashing crossed swords icon to open the combat interface."}, hint: -1, flashTab: 0, tabOpens: 440},
	{value: 440, name: "ENTER_RAT_PEN", progressOverlay: 11, text: []string{"Combat interface", "This is your combat interface. From here, you can select the attack style that you'll use in combat. Using different attack styles will give different types of experience. As well as this, monsters are weak to specific attack styles. Click on the gates to continue."}, arrow: &arrow{npc: -1, tile: [2]int{3110, 9518}, hasTile: true, position: "East", height: 128}, hint: 15, flashTab: -1},
	{value: 450, name: "ATTACK_RAT", progressOverlay: 11, text: []string{"Attacking", "It's time to slay some rats! To attack a rat, all you have to do is click on it. This will cause you to walk over and start hitting it."}, arrow: &arrow{npc: 3313}, hint: -1, flashTab: -1},
	{value: 460, name: "FIGHTING_RAT", progressOverlay: 11, text: []string{"Sit back and watch", "While you are fighting you will see a bar over your head. The bar shows how much health you have left. Your opponent will have one too. You will continue to attack the rat until it's dead or you do something else."}, arrow: &arrow{npc: 3313}, hint: -1, flashTab: -1},
	{value: 470, name: "RAT_KILLED", progressOverlay: 11, text: []string{"Well done, you've made your first kill!", "Pass through the gate and talk to the combat instructor. He will give you your next task."}, arrow: &arrow{npc: 3307}, hint: -1, flashTab: -1},
	{value: 480, name: "RANGE_RAT", progressOverlay: 12, text: []string{"Rat ranging", "Before you can use the shortbow and arrows you'll need to equip them by clicking on them. Once equipped with the ranging gear, try killing another rat. You don't need to enter the pen this time. To attack a rat, just click on it."}, arrow: &arrow{npc: 3313}, hint: 16, flashTab: -1, highlights: []highlight{{item: 882, style: 7034, arg: 0}, {item: 841, style: 7034, arg: 0}}},
	{value: 490, name: "RANGING_RAT", progressOverlay: 12, text: []string{"Rat ranging", "Before you can use the shortbow and arrows you'll need to equip them by clicking on them. Once equipped with the ranging gear, try killing another rat. You don't need to enter the pen this time. To attack a rat, just click on it."}, arrow: &arrow{npc: 3313}, hint: -1, flashTab: -1},
	{value: 500, name: "COMBAT_LADDER", progressOverlay: 12, text: []string{"Moving on", "You have completed the tasks here. To move on, click on the indicated ladder. If you need to go over any of what you learnt here, just talk to the combat instructor and he'll tell you what he can."}, arrow: &arrow{npc: -1, tile: [2]int{3111, 9526}, hasTile: true, position: "Center", height: 128}, hint: 22, flashTab: -1},
	{value: 510, name: "OPEN_BANK", progressOverlay: 14, text: []string{"Banking", "This is the Bank of Gielinor, where you can store all your most valued items. To open your bank, just click on the indicated booth."}, arrow: &arrow{npc: -1, tile: [2]int{3122, 3124}, hasTile: true, position: "Center", height: 128}, hint: -1, flashTab: -1},
	{value: 520, name: "POLL_BOOTH", progressOverlay: 14, text: []string{"Banking", "This is your bank. You can store things here for safekeeping. To deposit something from your inventory, just click on it. You can withdraw things in the same way. To continue, close the bank and click on the indicated poll booth."}, arrow: &arrow{npc: -1, tile: [2]int{3119, 3121}, hasTile: true, position: "Center", height: 128}, hint: -1, flashTab: -1},
	{value: 525, name: "BANK_DOOR", progressOverlay: 14, text: []string{"Moving on", "Polls are run periodically to let the Old School RuneScape community vote on how the game should - or shouldn't - change. When you're ready, move on through the door indicated."}, arrow: &arrow{npc: -1, tile: [2]int{3125, 3124}, hasTile: true, position: "West", height: 128}, hint: -1, flashTab: -1},
	{value: 530, name: "ACCOUNT_TALK", progressOverlay: 15, text: []string{"Account Management", "The guide here will tell you all about your account. Just click on him to hear what he's got to say."}, arrow: &arrow{npc: 3310}, hint: -1, flashTab: -1},
	{value: 531, name: "OPEN_ACCOUNT", progressOverlay: 15, text: []string{"Account Management", "Click on the flashing icon to open your Account Management menu."}, hint: -1, flashTab: 8, tabOpens: 532},
	{value: 532, name: "ACCOUNT_OPENED", progressOverlay: 15, text: []string{"Account Management", "This is your Account Management menu where you can control various aspects of your account. Talk to the Account Guide to learn more."}, arrow: &arrow{npc: 3310}, hint: -1, flashTab: -1},
	{value: 540, name: "ACCOUNT_DOOR", progressOverlay: 15, text: []string{"Moving on", "Continue through the next door."}, arrow: &arrow{npc: -1, tile: [2]int{3130, 3124}, hasTile: true, position: "West", height: 128}, hint: 17, flashTab: -1},
	{value: 550, name: "PRAYER_TALK", progressOverlay: 16, hideText: true, arrow: &arrow{npc: 3319}, hint: -1, flashTab: -1},
	{value: 560, name: "OPEN_PRAYER", progressOverlay: 16, text: []string{"Prayer menu", "Click on the flashing icon to open the Prayer menu."}, hint: -1, flashTab: 5, tabOpens: 570},
	{value: 570, name: "PRAYER_OPENED", progressOverlay: 16, text: []string{"Prayer menu", "Talk with Brother Brace and he'll tell you about prayers."}, arrow: &arrow{npc: 3319}, hint: -1, flashTab: -1},
	{value: 610, name: "PRAYER_DOOR", progressOverlay: 17, text: []string{"Your final instructor!", "You're almost finished on tutorial island. Pass through the door to find the path leading to your final instructor."}, arrow: &arrow{npc: -1, tile: [2]int{3122, 3102}, hasTile: true, position: "North", height: 128}, hint: 18, flashTab: -1},
	{value: 620, name: "MAGIC_TALK", progressOverlay: 18, text: []string{"Your final instructor!", "Follow the path to the wizard's house, where you will be shown how to cast spells. When you get there, just talk with the magic instructor."}, arrow: &arrow{npc: 3309}, hint: -1, flashTab: -1},
	{value: 630, name: "OPEN_MAGIC", progressOverlay: 18, text: []string{"Open up your final menu", "Open up the magic interface by clicking on the flashing icon."}, hint: -1, flashTab: 6, tabOpens: 640},
	{value: 640, name: "MAGIC_OPENED", progressOverlay: 18, text: []string{"Magic", "This is your magic interface. All of your spells can be found here. The list is currently filtered to only show the spells you have the Magic level for. You can change this in the filter menu. Talk to the instructor to continue."}, arrow: &arrow{npc: 3309}, hint: -1, flashTab: -1},
	{value: 650, name: "CAST_WIND_STRIKE", progressOverlay: 20, text: []string{"Magic casting", "You now have some runes. All spells require runes to cast them. Look for the Wind Strike spell in your magic interface. Click on this spell to select it and then click on a chicken to cast it. Talk to the instructor if you need more runes."}, arrow: &arrow{npc: 3316}, hint: 19, flashTab: -1, uiHighlight: []int{3, 3, 14286859, -1, 7034, 0}},
	{value: 670, name: "WIND_STRIKE_CAST", progressOverlay: 20, text: []string{"To the mainland!", "You're nearly finished with the tutorial. All you need to do now is move on to the mainland. Just speak with the magic instructor to continue."}, arrow: &arrow{npc: 3309}, hint: 20, flashTab: -1},
	{value: 671, name: "LEAVE_TALK", progressOverlay: 20, text: []string{"To the mainland!", "You're nearly finished with the tutorial. All you need to do now is move on to the mainland. Just speak with the magic instructor to continue."}, arrow: &arrow{npc: 3309}, hint: 20, flashTab: -1},
	{value: 680, name: "HOME_TELEPORT", progressOverlay: 20, text: []string{"To the mainland!", "You're nearly finished with the tutorial. All you need to do now is move on to the mainland. Cast your Home Teleport spell to be taken to Lumbridge."}, hint: 23, flashTab: -1, uiHighlight: []int{3, 3, 14286854, -1, 7034, 0}},
	{value: 1000, name: "COMPLETED", progressOverlay: 20, hint: -1, flashTab: -1},
}

type leaf struct {
	id       int
	tile     [2]int
	rotation int
}

type passage struct {
	closed []leaf
	open   []leaf
	sound  int
}

const passageTicks = 2

var passages = []passage{
	{closed: []leaf{{id: 9398, tile: [2]int{3098, 3107}, rotation: 0}}, open: []leaf{{id: 1539, tile: [2]int{3097, 3107}, rotation: 1}}, sound: 62},
	{closed: []leaf{{id: 9709, tile: [2]int{3079, 3084}, rotation: 0}}, open: []leaf{{id: 1539, tile: [2]int{3078, 3084}, rotation: 1}}, sound: 62},
	{closed: []leaf{{id: 9710, tile: [2]int{3072, 3090}, rotation: 2}}, open: []leaf{{id: 1539, tile: [2]int{3073, 3090}, rotation: 3}}, sound: 62},
	{closed: []leaf{{id: 9716, tile: [2]int{3086, 3126}, rotation: 3}}, open: []leaf{{id: 1539, tile: [2]int{3086, 3125}, rotation: 0}}, sound: 62},
	{closed: []leaf{{id: 9721, tile: [2]int{3125, 3124}, rotation: 0}}, open: []leaf{{id: 1539, tile: [2]int{3124, 3124}, rotation: 1}}, sound: 62},
	{closed: []leaf{{id: 9722, tile: [2]int{3130, 3124}, rotation: 0}}, open: []leaf{{id: 1539, tile: [2]int{3129, 3124}, rotation: 1}}, sound: 62},
	{closed: []leaf{{id: 9723, tile: [2]int{3122, 3102}, rotation: 1}}, open: []leaf{{id: 1539, tile: [2]int{3122, 3103}, rotation: 2}}, sound: 62},
	{closed: []leaf{{id: 9470, tile: [2]int{3089, 3092}, rotation: 2}, {id: 9708, tile: [2]int{3089, 3091}, rotation: 2}}, open: []leaf{{id: 1566, tile: [2]int{3090, 3092}, rotation: 1}, {id: 1565, tile: [2]int{3091, 3092}, rotation: 1}}, sound: 67},
	{closed: []leaf{{id: 9718, tile: [2]int{3094, 9502}, rotation: 2}, {id: 9717, tile: [2]int{3094, 9503}, rotation: 2}}, open: []leaf{{id: 1573, tile: [2]int{3095, 9502}, rotation: 3}, {id: 1573, tile: [2]int{3095, 9503}, rotation: 1}}, sound: 71},
	{closed: []leaf{{id: 9719, tile: [2]int{3111, 9518}, rotation: 0}, {id: 9720, tile: [2]int{3111, 9519}, rotation: 0}}, open: []leaf{{id: 1573, tile: [2]int{3110, 9518}, rotation: 3}, {id: 1574, tile: [2]int{3110, 9519}, rotation: 1}}, sound: 71},
}
