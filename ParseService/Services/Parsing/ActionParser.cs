using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;
using System.Linq;

namespace Services.Parsing
{
    public class ActionParser
    {

        public ActionParser()
        {
        }

        static Dictionary<int, LogParserBase> Parsers = new()
                {         {1, new DamageParser() }
                        , {2, new HealParser() }
                        , {3, new DamageOverTimeParser() }
                        , {4, new DamageOverTimeNoActorParser() }
                        , {5, new DamageShieldParser() }
                        , {6, new MissParser() }
                        , {7, new LootParser() }
                        , {8, new SlainParser() }
                        , {9, new ResistedParser() }
                        , {10, new BeginCastingParser() }
                        , {11, new InteruptedParser() }
                        , {12, new AffectedBySpellParser() }
                        , {13, new ActivateDiscParser() } 
                };

        private static readonly LogParserBase UnknownParser = new UnknownParser();

        public static LogParserBase FindParser(string input)
        {
            var parser = Parsers.OrderBy(x => x.Key).Where(x => x.Value.CanParse(input)).FirstOrDefault();
            if (parser.Value != null)
            {
                return parser.Value;
            }
            return UnknownParser;
        }


        public static PlayerAction Parse(string input)
        {
            var parser = FindParser(input);
            return parser.Parse(input);
        }
    }
}