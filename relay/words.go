// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// checkWordList is the page's CHECK_WORDS (share-words.ts): a link's two check words are two of these, picked by the
// first two bytes of the words key's HMAC (linkkeys.go).
var checkWordList = [256]string{
	"acorn", "anchor", "ant", "apple", "arrow", "attic", "bagel", "ball", "banana", "barn", "basket", "beach", "bear", "bell", "berry", "bike",
	"birch", "bison", "blanket", "boat", "book", "bottle", "bread", "brick", "bridge", "bucket", "butter", "cabin", "cactus", "cake", "camel", "candy",
	"canoe", "canyon", "carrot", "castle", "cat", "cave", "cedar", "chair", "cheese", "cherry", "city", "cliff", "clock", "cloud", "coin", "compass",
	"cookie", "coral", "corn", "crab", "crane", "cream", "crow", "curry", "daisy", "deer", "desert", "desk", "dog", "dolphin", "donkey", "donut",
	"dove", "drum", "duck", "eagle", "earth", "egg", "elk", "falcon", "farm", "fence", "fern", "field", "flag", "flame", "flower", "flute",
	"forest", "fork", "fox", "frog", "frost", "garden", "garlic", "glove", "goat", "goose", "gorilla", "grape", "grass", "guitar", "hammer", "harbor",
	"hare", "hawk", "helmet", "hill", "hippo", "honey", "horn", "horse", "hotel", "house", "ice", "island", "jacket", "jaguar", "juice", "jungle",
	"kettle", "kitchen", "kite", "koala", "ladder", "lake", "lamp", "leaf", "library", "lily", "lime", "lion", "lizard", "llama", "lobster", "magnet",
	"mango", "maple", "market", "mask", "meadow", "melon", "milk", "mirror", "monkey", "moon", "moss", "mouse", "museum", "needle", "noodle", "ocean",
	"office", "olive", "onion", "orange", "otter", "owl", "palace", "palm", "panda", "paper", "park", "parrot", "pasta", "peach", "pebble", "pelican",
	"pencil", "penguin", "pepper", "piano", "pig", "pillow", "pine", "pizza", "planet", "plum", "pond", "pony", "puma", "pumpkin", "rabbit", "radio",
	"rain", "raven", "rhino", "rice", "ring", "river", "robin", "rock", "rope", "rose", "salad", "salmon", "salt", "sand", "scarf", "school",
	"seal", "shark", "sheep", "shell", "shield", "shoe", "sky", "sloth", "snail", "snake", "snow", "sofa", "soup", "spider", "spoon", "squid",
	"stadium", "star", "station", "stone", "storm", "stove", "stream", "sugar", "sun", "swan", "table", "temple", "tent", "ticket", "tiger", "toad",
	"toast", "tomato", "torch", "tower", "train", "tree", "trout", "trumpet", "tulip", "tuna", "turkey", "turtle", "valley", "vase", "village", "waffle",
	"wagon", "wallet", "walrus", "wasp", "wave", "whale", "wheel", "whistle", "willow", "wind", "wolf", "wombat", "yarn", "yogurt", "zebra", "zoo",
}
