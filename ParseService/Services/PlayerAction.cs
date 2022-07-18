using System;
using System.Threading;

namespace Services
{
    public class PlayerAction
    {
        public ParseMatchTypes ParseMatchType { get; private set; }
        public int ActionSequence { get; set; }

        public PlayerAction(ParseMatchTypes parseMatchType)
        {
            this.ParseMatchType = parseMatchType;
            //this.ActionSequence = 
        }

        private PlayerAction() { }

        public static PlayerAction FailedParse(string line)
        {
            return new PlayerAction { ParseMatchType = ParseMatchTypes.ParseFailed, ParsedLine = line };
        }

        public static PlayerAction Unknown { get { return new PlayerAction { ParseMatchType = ParseMatchTypes.ParseFailed }; } }

        public string ActingActor { get; set; }
        public string Action { get; internal set; }
        public string TargetActor { get; internal set; }
        public int Amount { get; internal set; }
        public string Extra { get; internal set; }
        public DateTime EventOccuredAt { get; internal set; }
        public string Skill { get; set; }
        public int UnrealizedAmount { get; set; }
        public string Type { get; internal set; }
        public string What { get; internal set; }
        public Guid CombatId { get;  set; }
        public string ParsedLine { get; internal set; }
    }
}