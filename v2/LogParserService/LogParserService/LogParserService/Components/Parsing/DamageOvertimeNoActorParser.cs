using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class DamageOverTimeNoActorParser : LogParserBase
    {
        private readonly static Regex damageOverTimeRegexNoActor = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'target'[a-zA-Z\s'`]+?) has taken (?'amount'\d+) (?'type'.+?) by (?'skill'[a-zA-Z\s'\.]+)( by)?\.(\s\(?'extra'[a-zA-Z]+?\))?$"
               , RegexOptions.IgnoreCase | RegexOptions.Compiled
               , TimeSpan.FromMilliseconds(200));
        public override bool CanParse(string input)
        {
            return false; // damageOverTimeRegexNoActor.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            //var pa = new PlayerAction(ParseMatchTypes.DamageOverTime);
            //var match = damageOverTimeRegexNoActor.Match(input);

            //pa.EventOccuredAt = ParseDate(match);
            //pa.TargetActor = match.Groups["target"].Captures[0].Value;
            //pa.Amount = int.Parse(match.Groups["amount"].Captures[0].Value);
            //pa.Type = match.Groups["type"].Captures[0].Value;
            //pa.Skill = match.Groups["skill"].Captures[0].Value;

            var match = damageOverTimeRegexNoActor.Match(input);
            var pa = Match(match, ParseMatchTypes.DamageOverTime);

            pa.Action = "Damage Over Time";

            return pa;
        }
    }
}