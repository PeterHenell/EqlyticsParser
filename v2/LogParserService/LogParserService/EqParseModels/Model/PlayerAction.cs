
using System;
using System.Threading;

namespace EqParseModels.Models
{
    public class PlayerAction
    {
       
        public ParseMatchTypes ParseMatchType { get; private set; }
        public long ActionSequence { get; set; }

        public PlayerAction(ParseMatchTypes parseMatchType)
        {
            ParseMatchType = parseMatchType;
            ActionId = Guid.NewGuid();
        }

        private PlayerAction() {
        }

        public static PlayerAction FailedParse(string line)
        {
            return new PlayerAction { ParseMatchType = ParseMatchTypes.ParseFailed, ParsedLine = line };
        }

        public static PlayerAction Unknown { get { return new PlayerAction { ParseMatchType = ParseMatchTypes.ParseFailed }; } }

        public string ActingActor { get; set; }
        public string Action { get; set; }
        public string TargetActor { get; set; }
        public int? Amount { get; set; }
        public string Extra { get; set; }
        public DateTime EventOccuredAt { get; set; }
        public string Skill { get; set; }
        public int? UnrealizedAmount { get; set; }
        public string Type { get; set; }
        public string What { get; set; }
        public Guid CombatId { get; set; }
        public string ParsedLine { get; set; }
        public Guid ActionId { get; internal set; }
        public bool ActingActorIsPlayer { get; set; }
        public bool TargetActorIsPlayer { get; set; } = false;
    }
}