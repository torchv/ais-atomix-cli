import com.torchv.infra.atomix.util.CommandLineTokenizer;
import java.util.Arrays;
public class TokenizerContract {
    public static void main(String[] args) {
        var actual = CommandLineTokenizer.tokenize(args[0]);
        var expected = Arrays.asList(args).subList(1, args.length);
        if (!actual.equals(expected)) throw new AssertionError(actual);
    }
}
