using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public class AffectedBySpellParser : LogParserBase
    {
        private readonly static Regex damageRegex = new Regex(@"^\[(.+)\] (?'actor'[a-zA-Z\s'`]+?) is (?'skill'.*).$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return damageRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var pa = new PlayerAction(ParseMatchTypes.AffectedBySpell);
            var match = damageRegex.Match(input);

            pa.EventOccuredAt = ParseDate(match);
            pa.ActingActor = match.Groups["actor"].Captures[0].Value;
            pa.Skill = match.Groups["skill"].Captures[0].Value;
            
            return pa;
        }
    }
}