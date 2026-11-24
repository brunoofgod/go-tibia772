// Valores do enum RESULT, tirados do DWARF de bin/game (nomes Go escritos a partir dos originais).

package result

// Valores de RESULT.
const (
	Error               Result = -1 // ERROR
	NoError             Result = 0  // NOERROR
	NotAccessible       Result = 1  // NOTACCESSIBLE
	NotMovable          Result = 2  // NOTMOVABLE
	NotTakable          Result = 3  // NOTTAKABLE
	NoRoom              Result = 4  // NOROOM
	OutOfRange          Result = 5  // OUTOFRANGE
	OutOfHome           Result = 6  // OUTOFHOME
	CannotThrow         Result = 7  // CANNOTTHROW
	TooHeavy            Result = 8  // TOOHEAVY
	CrossReference      Result = 9  // CROSSREFERENCE
	ContainerFull       Result = 10 // CONTAINERFULL
	WrongPosition       Result = 11 // WRONGPOSITION
	WrongPosition2      Result = 12 // WRONGPOSITION2
	WrongClothes        Result = 13 // WRONGCLOTHES
	HandsNotFree        Result = 14 // HANDSNOTFREE
	HandBlocked         Result = 15 // HANDBLOCKED
	OneWeaponOnly       Result = 16 // ONEWEAPONONLY
	NoMatch             Result = 17 // NOMATCH
	NotCumulable        Result = 18 // NOTCUMULABLE
	TooManyParts        Result = 19 // TOOMANYPARTS
	EmptyContainer      Result = 20 // EMPTYCONTAINER
	SplitObject         Result = 21 // SPLITOBJECT
	NoKeyMatch          Result = 22 // NOKEYMATCH
	Upstairs            Result = 23 // UPSTAIRS
	Downstairs          Result = 24 // DOWNSTAIRS
	CreatureNotExisting Result = 25 // CREATURENOTEXISTING
	PlayerNotExisting   Result = 26 // PLAYERNOTEXISTING
	PlayerNotOnline     Result = 27 // PLAYERNOTONLINE
	NameAmbiguous       Result = 28 // NAMEAMBIGUOUS
	NotUsable           Result = 29 // NOTUSABLE
	FedUp               Result = 30 // FEDUP
	Destroyed           Result = 31 // DESTROYED
	SpellUnknown        Result = 32 // SPELLUNKNOWN
	LowMagicLevel       Result = 33 // LOWMAGICLEVEL
	MagicItem           Result = 34 // MAGICITEM
	NotEnoughMana       Result = 35 // NOTENOUGHMANA
	NoSkill             Result = 36 // NOSKILL
	TargetLost          Result = 37 // TARGETLOST
	OutOfAmmo           Result = 38 // OUTOFAMMO
	NoCreature          Result = 39 // NOCREATURE
	TooLong             Result = 40 // TOOLONG
	TargetOutOfRange    Result = 41 // TARGETOUTOFRANGE
	TargetHidden        Result = 42 // TARGETHIDDEN
	AttackNotAllowed    Result = 43 // ATTACKNOTALLOWED
	NoWay               Result = 44 // NOWAY
	LoginError          Result = 45 // LOGINERROR
	LoginAbort          Result = 46 // LOGINABORT
	ProtectionZone      Result = 47 // PROTECTIONZONE
	EnterProtectionZone Result = 48 // ENTERPROTECTIONZONE
	Exhausted           Result = 49 // EXHAUSTED
	NotInvited          Result = 50 // NOTINVITED
	NoPremiumAccount    Result = 51 // NOPREMIUMACCOUNT
	MoveNotPossible     Result = 52 // MOVENOTPOSSIBLE
	AlreadyTrading      Result = 53 // ALREADYTRADING
	PartnerTrading      Result = 54 // PARTNERTRADING
	TooManyObjects      Result = 55 // TOOMANYOBJECTS
	TooManySlaves       Result = 56 // TOOMANYSLAVES
	NotTurnable         Result = 57 // NOTTURNABLE
	SecureMode          Result = 58 // SECUREMODE
	NotEnoughSoulPoints Result = 59 // NOTENOUGHSOULPOINTS
	LowLevel            Result = 60 // LOWLEVEL
)

var names = map[Result]string{
	Error:               "ERROR",
	NoError:             "NOERROR",
	NotAccessible:       "NOTACCESSIBLE",
	NotMovable:          "NOTMOVABLE",
	NotTakable:          "NOTTAKABLE",
	NoRoom:              "NOROOM",
	OutOfRange:          "OUTOFRANGE",
	OutOfHome:           "OUTOFHOME",
	CannotThrow:         "CANNOTTHROW",
	TooHeavy:            "TOOHEAVY",
	CrossReference:      "CROSSREFERENCE",
	ContainerFull:       "CONTAINERFULL",
	WrongPosition:       "WRONGPOSITION",
	WrongPosition2:      "WRONGPOSITION2",
	WrongClothes:        "WRONGCLOTHES",
	HandsNotFree:        "HANDSNOTFREE",
	HandBlocked:         "HANDBLOCKED",
	OneWeaponOnly:       "ONEWEAPONONLY",
	NoMatch:             "NOMATCH",
	NotCumulable:        "NOTCUMULABLE",
	TooManyParts:        "TOOMANYPARTS",
	EmptyContainer:      "EMPTYCONTAINER",
	SplitObject:         "SPLITOBJECT",
	NoKeyMatch:          "NOKEYMATCH",
	Upstairs:            "UPSTAIRS",
	Downstairs:          "DOWNSTAIRS",
	CreatureNotExisting: "CREATURENOTEXISTING",
	PlayerNotExisting:   "PLAYERNOTEXISTING",
	PlayerNotOnline:     "PLAYERNOTONLINE",
	NameAmbiguous:       "NAMEAMBIGUOUS",
	NotUsable:           "NOTUSABLE",
	FedUp:               "FEDUP",
	Destroyed:           "DESTROYED",
	SpellUnknown:        "SPELLUNKNOWN",
	LowMagicLevel:       "LOWMAGICLEVEL",
	MagicItem:           "MAGICITEM",
	NotEnoughMana:       "NOTENOUGHMANA",
	NoSkill:             "NOSKILL",
	TargetLost:          "TARGETLOST",
	OutOfAmmo:           "OUTOFAMMO",
	NoCreature:          "NOCREATURE",
	TooLong:             "TOOLONG",
	TargetOutOfRange:    "TARGETOUTOFRANGE",
	TargetHidden:        "TARGETHIDDEN",
	AttackNotAllowed:    "ATTACKNOTALLOWED",
	NoWay:               "NOWAY",
	LoginError:          "LOGINERROR",
	LoginAbort:          "LOGINABORT",
	ProtectionZone:      "PROTECTIONZONE",
	EnterProtectionZone: "ENTERPROTECTIONZONE",
	Exhausted:           "EXHAUSTED",
	NotInvited:          "NOTINVITED",
	NoPremiumAccount:    "NOPREMIUMACCOUNT",
	MoveNotPossible:     "MOVENOTPOSSIBLE",
	AlreadyTrading:      "ALREADYTRADING",
	PartnerTrading:      "PARTNERTRADING",
	TooManyObjects:      "TOOMANYOBJECTS",
	TooManySlaves:       "TOOMANYSLAVES",
	NotTurnable:         "NOTTURNABLE",
	SecureMode:          "SECUREMODE",
	NotEnoughSoulPoints: "NOTENOUGHSOULPOINTS",
	LowLevel:            "LOWLEVEL",
}
