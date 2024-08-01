using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class AffectedBySpellParser : LogParserBase
    {
        private readonly static Regex damageRegex = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'actor'[a-zA-Z\s'`]+?) is (?'skill'.*).$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return damageRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var match = damageRegex.Match(input);
            var pa = Match(match, ParseMatchTypes.AffectedBySpell);


            return pa;
        }
    }
}