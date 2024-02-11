using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class ActivateDiscParser : LogParserBase
    {
        private readonly static Regex damageRegex = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'actor'[a-zA-Z\s'`]+?) (activate|activates) (?'skill'.*?)( Discipline|).$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return damageRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var match = damageRegex.Match(input);
            var pa = Match(match, ParseMatchTypes.ActivateDiscs);

            return pa;
        }


    }
}