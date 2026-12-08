export default {
  // Keep the token sheet as the single source of colors.
  ignoreFiles: ["**/design-tokens.css", "**/*.min.css"],
  rules: {
    // No raw colors anywhere except the token sheet.
    "color-no-hex": true,
    "color-named": "never",

    // Spacing may only use the 8pt scale via var(--space-*), 0 and auto.
    "declaration-property-value-disallowed-list": {
      "/^(margin|padding|gap|row-gap|column-gap|inset)(-.*)?$/": [
        "/^(?!0$|auto$|var\\(--space).*(px|rem|em)$/",
      ],
    },

    // Blanket overrides hide component states; states must stay reachable.
    "declaration-no-important": true,

    "selector-max-id": 0,
    "max-nesting-depth": 3,
  },
};
