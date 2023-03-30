using ParseService.Model;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public class UnknownParser : LogParserBase
    {
        public override bool CanParse(string line)
        {
            return true;
        }

        public override PlayerAction Parse(string line)
        {
            Console.Error.WriteLine(line);
            return PlayerAction.FailedParse(line);
        }
    }
}
