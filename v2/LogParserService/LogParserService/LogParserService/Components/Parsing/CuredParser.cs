using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class CuredParser : LogParserBase
    {
        private readonly static Regex regexp = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'target'[a-zA-Z\s'`]+?) is cured of (?'skill'.*) by (?'actor'.*).$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return regexp.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var match = regexp.Match(input);
            var pa = Match(match, ParseMatchTypes.Cured);


            return pa;
        }
    }
}