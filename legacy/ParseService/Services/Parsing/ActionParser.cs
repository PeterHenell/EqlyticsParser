using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;
using System.Linq;
using ParseService.Model;

namespace Services.Parsing
{
    public class ActionParser
    {

        public ActionParser()
        {
        }

        static readonly List<LogParserBase> Parsers = new()
                {          new DamageParser()
                        ,  new HealParser()
                        ,  new DamageOverTimeParser()
                        ,  new DamageOverTimeNoActorParser()
                        ,  new DamageShieldParser()
                        ,  new MissParser()
                        ,  new CuredParser()
                        ,  new LootParser()
                        ,  new SlainParser()
                        ,  new ResistedParser()
                        ,  new BeginCastingParser()
                        ,  new InteruptedParser()
                        ,  new CuredParser()
                        ,  new ActivateDiscParser()
                        ,  new AffectedBySpellParser()
                        ,  new RaidParser()
                };

        private static readonly LogParserBase UnknownParser = new UnknownParser();

        public static LogParserBase FindParser(string input)
        {
            for (int i = 0; i < Parsers.Count; i++)
            {
                if (Parsers[i].CanParse(input))
                {
                    return Parsers[i];
                }
            }
            return UnknownParser;
        }


        public static PlayerAction Parse(string input)
        {
            var parser = FindParser(input);
            var pa = parser.Parse(input);
            return pa;
        }
    }
}