//using System.Collections.Generic;
//using System.Threading.Tasks;
//using Services;
//using Services.Parsing;

//namespace Services
//{
//    public class ActionParseService : ParserBase
//    {
//        private readonly IActionConsumer output;
//        private readonly ActionParser parser;
//        private readonly CombatParser combatParser;

//        public ActionParseService(string PlayerName, IActionConsumer output, CombatParser combatParser)
//        {
//            this.output = output;
//            //this.parser = new ActionParser();
//            this.combatParser = combatParser;
//        }

//        public async Task Parse(IEnumerable<string> lines)
//        {
//            await output.Consume(ToPlayerActions(lines));
//        }

//        private IEnumerable<PlayerAction> ToPlayerActions(IEnumerable<string> lines)
//        {
//            foreach (var line in lines)
//                yield return combatParser.Action(ActionParser.Parse(line));
//        }
//    }
//}