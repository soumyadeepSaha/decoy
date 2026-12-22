# The name detector

A tagger that marks each word as part of a person, organisation or place name, or none of these. Decoy acts only on people. The other two are learned because they are what people get confused with.

## Shape

| Stage | Size |
|---|---|
| Word features (the word, its letter shape, prefixes, suffixes, 3 and 4 letter pieces), hashed | 65,536 buckets × 32 |
| Convolution over 5 words, ReLU | 96 |
| Convolution over 5 words, ReLU | 64 |
| Output | 7 tags |

2,143,847 weights in all, stored as int8 in `nn/model.bin` (2 MB). Every word is judged with four words of context either side. There is no recurrent state, so a paragraph can be checked alone and cached.

Training is plain Adam with dropout. In 35% of cases the word itself is hidden from the network, which forces it to learn from spelling and context instead of memorising names.

## Data

| Source | Used for | Licence |
|---|---|---|
| [UNER English-EWT](https://github.com/UniversalNER/UNER_English-EWT) on [UD English-EWT](https://github.com/UniversalDependencies/UD_English-EWT): emails, reviews, forums, blogs | training, tuning, test | CC BY-SA 4.0 |
| [WNUT-17](https://github.com/leondz/emerging_entities_17): tweets, comments | training, test | CC BY 4.0 |
| Synthetic prompts from `cmd/decoy-train`, filled with names from [Faker](https://github.com/joke2k/faker) in 32 locales | training, test | MIT |
| Source code, as text that holds no names | training | not redistributed |

The first two are downloaded by `train/fetch.sh` and are not part of this repository.

## Results

Test sets were never trained on. The synthetic test uses only names and prompt templates kept out of training.

```
bias 0.0
EWT test (emails, reviews, forums, human-labelled)
    exact span P 75.4 R 78.4 F1 76.9
    name words P 82.0 R 84.6
WNUT-17 test (noisy social media, human-labelled)
    exact span P 67.2 R 36.8 F1 47.6
    name words P 73.4 R 39.8
Unseen names in unseen prompt templates (synthetic)
    exact span P 94.7 R 89.4 F1 92.0
    name words P 98.4 R 93.6
bias 0.5
EWT test (emails, reviews, forums, human-labelled)
    exact span P 73.0 R 80.8 F1 76.7
    name words P 78.8 R 86.9
WNUT-17 test (noisy social media, human-labelled)
    exact span P 64.2 R 38.9 F1 48.5
    name words P 70.2 R 42.3
Unseen names in unseen prompt templates (synthetic)
    exact span P 93.9 R 90.3 F1 92.1
    name words P 97.9 R 94.3
bias 1.0
EWT test (emails, reviews, forums, human-labelled)
    exact span P 70.4 R 82.0 F1 75.7
    name words P 76.3 R 87.7
WNUT-17 test (noisy social media, human-labelled)
    exact span P 60.5 R 40.3 F1 48.4
    name words P 66.1 R 44.0
Unseen names in unseen prompt templates (synthetic)
    exact span P 93.2 R 91.5 F1 92.3
    name words P 97.3 R 95.3
```

"bias" shifts the decision toward hiding. Decoy ships with 0.5. "Name words" counts single words, which is what matters for leaks: catching "Priya" but not "Sharma" counts as half.

On code, false alarms are the concern. Across 27,250 lines of `net/http`, `encoding/json` and `strings` from the Go standard library, which were kept out of training, the network together with Decoy's code rules flagged 45 words as names. Most were `Marshal`. That word and a few like it are now on a stop list, which brings the count on the same files to 7.

## Limits

- Latin script only.
- Weak on lower-case nicknames and on names that are also everyday words.
- The synthetic score is flattering, since the test prompts were written by the same hand as the training ones. Trust the EWT row.

## Train it again

```sh
train/fetch.sh
go run ./cmd/decoy-train                 # under fifteen minutes on two CPU cores
go run ./cmd/decoy-train -eval           # score the current model
```

By default the source code comes from your Go installation. The shipped model also saw the Python standard library and a few JavaScript packages, passed with `-code`.
